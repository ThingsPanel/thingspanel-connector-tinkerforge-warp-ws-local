// Disposable lab fixture server; no live device connectivity; TLS control fixture is synthetic only.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/gorilla/websocket"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"
	"sync/atomic"
	"time"
)

func evt(topic string, payload any) any { return map[string]any{"topic": topic, "payload": payload} }

var digestRE = regexp.MustCompile(`([a-z_]+)=(?:"([^"]*)"|([^, ]+))`)

func fixtureDigestOK(r *http.Request) bool {
	h := r.Header.Get("Authorization")
	if !strings.HasPrefix(h, "Digest ") {
		return false
	}
	f := map[string]string{}
	for _, m := range digestRE.FindAllStringSubmatch(h[7:], -1) {
		v := m[2]
		if v == "" {
			v = m[3]
		}
		f[m[1]] = v
	}
	hash := func(v string) string { h := sha256.Sum256([]byte(v)); return hex.EncodeToString(h[:]) }
	if f["username"] != "fixture-control" || f["realm"] != "warp-fixture" || f["nonce"] != "fixture-run-only" || f["uri"] != r.URL.RequestURI() || f["qop"] != "auth" || f["nc"] != "00000001" || f["cnonce"] == "" || f["algorithm"] != "SHA-256" {
		return false
	}
	return f["response"] == hash(hash("fixture-control:warp-fixture:fixture-only-not-real")+":fixture-run-only:"+f["nc"]+":"+f["cnonce"]+":auth:"+hash(r.Method+":"+r.URL.RequestURI()))
}
func installControlFixture(mux *http.ServeMux, attempts *atomic.Int32) {
	var stopped, writes, readbacks atomic.Int32
	mux.HandleFunc("/evse/slots", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			w.WriteHeader(405)
			return
		}
		n := 32000
		if stopped.Load() > 0 {
			n = 0
			readbacks.Add(1)
		}
		_ = json.NewEncoder(w).Encode([]any{nil, nil, nil, nil, map[string]any{"active": true, "max_current": n}})
	})
	mux.HandleFunc("/evse/stop_charging", func(w http.ResponseWriter, r *http.Request) {
		b, e := io.ReadAll(io.LimitReader(r.Body, 64))
		if e != nil || r.Method != "POST" || string(b) != "null" {
			w.WriteHeader(400)
			return
		}
		writes.Add(1)
		stopped.Store(1)
		w.WriteHeader(200)
	})
	// Independent fixture diagnostic, no state-changing route; only isolated TLS fixture.
	mux.HandleFunc("/fixture/observed", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			w.WriteHeader(405)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"write_count": writes.Load(), "manual_slot_blocked": stopped.Load() > 0, "post_write_readbacks": readbacks.Load(), "control_attempts": attempts.Load()})
	})
}
func protectedFixture(mux *http.ServeMux, attempts *atomic.Int32) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.URL.Path != "/fixture/observed" {
			attempts.Add(1)
		}
		if r.URL.Path != "/fixture/observed" && !fixtureDigestOK(r) {
			w.Header().Set("WWW-Authenticate", `Digest realm="warp-fixture",nonce="fixture-run-only",algorithm=SHA-256,qop="auth"`)
			w.WriteHeader(401)
			return
		}
		mux.ServeHTTP(w, r)
	})
}
func serve(port, typ, uid string, features []string, events []any) {
	mux := http.NewServeMux()
	var attempts atomic.Int32
	control := port == "8443" || port == "8444"
	if control {
		installControlFixture(mux, &attempts)
	}

	mux.HandleFunc("/info/name", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			w.WriteHeader(405)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"uid": uid, "name": uid, "type": typ, "display_type": typ + " synthetic"})
	})
	mux.HandleFunc("/info/features", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			w.WriteHeader(405)
			return
		}
		json.NewEncoder(w).Encode(features)
	})
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			w.WriteHeader(405)
			return
		}
		up := websocket.Upgrader{}
		c, e := up.Upgrade(w, r, nil)
		if e != nil {
			return
		}
		defer c.Close()
		var buf strings.Builder
		enc := json.NewEncoder(&buf)
		for _, event := range events {
			enc.Encode(event)
		}
		c.WriteMessage(websocket.TextMessage, []byte(buf.String()))
		c.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, "synthetic snapshot"), time.Now().Add(time.Second))
	})
	if control {

		log.Fatal(http.ListenAndServeTLS(":"+port, "/fixture-cert.pem", "/fixture-key.pem", protectedFixture(mux, &attempts)))
	} else {
		log.Fatal(http.ListenAndServe(":"+port, mux))
	}
}
func main() {
	warp4Events := []any{
		evt("evse/state", map[string]any{"iec61851_state": 2}), evt("evse/external_current", map[string]any{"current": 6000}), evt("evse/user_current", map[string]any{"current": 0}),
		evt("meters/0/value_ids", []int{209, 74, 13, 1, 17}), evt("meters/0/values", []any{3.5, -125, 0, 230, nil}),
		evt("ev/state", map[string]any{"soc": 0}), evt("power_manager/low_level_state", map[string]any{"is_3phase": true}),
	}
	go serve("8443", "warp4", "TP819-P059-WARP4", []string{"meters", "iso15118", "phase_switch"}, warp4Events)
	go serve("8444", "warp4", "TP819-P059-WARP4-DENY", []string{"meters", "iso15118", "phase_switch"}, warp4Events)
	go serve("8081", "warp2", "TP819-P059-WARP2", []string{"meter", "meter_all_values"}, []any{
		evt("evse/state", map[string]any{"iec61851_state": 1}), evt("evse/external_current", map[string]any{"current": 7000}),
		evt("meter/values", map[string]any{"power": 320, "energy_abs": 12.5, "energy_rel": 0}), evt("meter/all_values", []any{232, 233, 234, 0, 4, 5}),
		evt("power_manager/low_level_state", map[string]any{"is_3phase": true}),
	})
	serve("8082", "wem", "TP819-P059-WEM", []string{}, []any{
		evt("evse/state", map[string]any{"iec61851_state": 99}), evt("meter/values", map[string]any{"power": 9999}),
		evt("power_manager/state", map[string]any{"external_control": 1}), evt("power_manager/low_level_state", map[string]any{"is_3phase": false}),
	})
}
