package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestDigestFixtureVerifiesPost(t *testing.T) {
	hash := func(v string) string { h := sha256.Sum256([]byte(v)); return hex.EncodeToString(h[:]) }
	signature := func(method string) string {
		return hash(hash("fixture-control:warp-fixture:fixture-only-not-real") + ":fixture-run-only:00000001:client:auth:" + hash(method+":/evse/stop_charging"))
	}
	header := func(method string) string {
		return fmt.Sprintf(`Digest username="fixture-control", realm="warp-fixture", nonce="fixture-run-only", uri="/evse/stop_charging", response="%s", algorithm=SHA-256, qop=auth, nc=00000001, cnonce="client"`, signature(method))
	}
	r := httptest.NewRequest(http.MethodPost, "https://example.invalid/evse/stop_charging", nil)
	r.Header.Set("Authorization", header("POST"))
	if !fixtureDigestOK(r) {
		t.Fatal("synthetic POST digest rejected")
	}
	r.Header.Set("Authorization", header("GET"))
	if fixtureDigestOK(r) {
		t.Fatal("fixture accepted GET digest for POST")
	}
}

// Independent fixture observation only; no simulated physical power claim.
func TestSeparateSlotFixturesAndPostWriteReadback(t *testing.T) {
	makeFixture := func() http.Handler {
		mux := http.NewServeMux()
		var attempts atomic.Int32
		installControlFixture(mux, &attempts)
		return protectedFixture(mux, &attempts)
	}
	own, deny := makeFixture(), makeFixture()
	send := func(h http.Handler, method, path, body string, auth bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "https://example.invalid"+path, strings.NewReader(body))
		if auth {
			hash := func(v string) string { v1 := sha256.Sum256([]byte(v)); return hex.EncodeToString(v1[:]) }
			sig := hash(hash("fixture-control:warp-fixture:fixture-only-not-real") + ":fixture-run-only:00000001:client:auth:" + hash(method+":"+path))
			r.Header.Set("Authorization", fmt.Sprintf(`Digest username="fixture-control", realm="warp-fixture", nonce="fixture-run-only", uri="%s", response="%s", algorithm=SHA-256, qop=auth, nc=00000001, cnonce="client"`, path, sig))
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	check := func(h http.Handler, writes, readbacks, attempts int, blocked bool) {
		t.Helper()
		w := send(h, "GET", "/fixture/observed", "", false)
		var o struct {
			Writes    int  `json:"write_count"`
			Readbacks int  `json:"post_write_readbacks"`
			Attempts  int  `json:"control_attempts"`
			Blocked   bool `json:"manual_slot_blocked"`
		}
		if json.Unmarshal(w.Body.Bytes(), &o) != nil || o.Writes != writes || o.Readbacks != readbacks || o.Attempts != attempts || o.Blocked != blocked {
			t.Fatalf("fixture state mismatch")
		}
	}
	check(own, 0, 0, 0, false)
	check(deny, 0, 0, 0, false)
	if send(own, "POST", "/evse/stop_charging", "null", false).Code != 401 {
		t.Fatal("anonymous stop accepted")
	}
	if send(own, "POST", "/evse/stop_charging", "{}", true).Code != 400 {
		t.Fatal("invalid body accepted")
	}
	if send(own, "POST", "/evse/stop_charging", "null", true).Code != 200 {
		t.Fatal("valid stop failed")
	}
	check(own, 1, 0, 3, true)
	check(deny, 0, 0, 0, false)
	if send(own, "GET", "/evse/slots", "", false).Code != 401 {
		t.Fatal("anonymous read accepted")
	}
	check(own, 1, 0, 3, true)
	if send(own, "GET", "/evse/slots", "", true).Code != 200 {
		t.Fatal("independent read failed")
	}
	check(own, 1, 1, 3, true)
	check(deny, 0, 0, 0, false)
}
