package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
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
