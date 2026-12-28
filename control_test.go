package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	sdk "github.com/thingspanel/device-connector-sdk-go"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestStrictStop(t *testing.T) {
	for _, v := range []string{`{"method":"stop_charging"}`, `{"method":"stop_charging","params":{}}`} {
		if !strictStop([]byte(v)) {
			t.Fatal(v)
		}
	}
	for _, v := range []string{`{"method":"start_charging"}`, `{"method":"stop_charging","params":{"x":true}}`, `{"method":"stop_charging","params":null}`, `{"method":"stop_charging","method":"start_charging"}`, `{"method":"stop_charging"}{}`, `{"method":"stop_charging","device_id":"other"}`} {
		if strictStop([]byte(v)) {
			t.Fatal(v)
		}
	}
}
func TestPostDigestMethodBinding(t *testing.T) {
	challenge := `Digest realm="fixture", nonce="abc", algorithm=SHA-256`
	got, e := authDigestMethod(challenge, "user", "fake", "/evse/stop_charging", "POST")
	if e != nil {
		t.Fatal(e)
	}
	hash := func(v string) string { x := sha256.Sum256([]byte(v)); return hex.EncodeToString(x[:]) }
	want := hash(hash("user:fixture:fake") + ":abc:" + hash("POST:/evse/stop_charging"))
	if !strings.Contains(got, `response="`+want+`"`) {
		t.Fatal("digest did not bind POST method")
	}
	old, e := authDigest(challenge, "user", "fake", "/evse/stop_charging")
	if e != nil || old == got {
		t.Fatal("GET and POST digests identical")
	}
}
func TestStopScope(t *testing.T) {
	v := map[string]any{"endpoint": "https://example.invalid", "username": "user", "password": "fake", "enable_stop_control": true}
	p := map[string]any{"remote_id": "warp-abc", "device_number": "warp-abc", "enable_stop_control": true}
	d := map[string]any{"id": "d", "tenant_id": "tenant", "device_number": "svc-d", "is_enabled": "enabled", "activate_flag": "active", "protocol_config": marshal(p), "voucher": marshal(map[string]any{"username": "token"})}
	a := map[string]any{"tenant_id": "tenant", "voucher": marshal(v), "devices": []any{d}}
	cfg := clone(v)
	cfg["remote_id"] = "warp-abc"
	cfg["device_number"] = "warp-abc"
	cfg["platform_device_number"] = "svc-d"
	raw := func() []byte { return []byte(marshal([]any{a})) }
	if !findStopScope(raw(), "d", "token", "svc-d", cfg) {
		t.Fatal("valid scope rejected")
	}
	for _, k := range []string{"tenant_id", "device_number", "is_enabled", "activate_flag", "voucher"} {
		old := d[k]
		d[k] = "other"
		if findStopScope(raw(), "d", "token", "svc-d", cfg) {
			t.Fatalf("accepted %s mismatch", k)
		}
		d[k] = old
	}
	if findStopScope(raw(), "d", "wrong", "svc-d", cfg) {
		t.Fatal("accepted wrong voucher")
	}
	cfg["enable_stop_control"] = false
	if findStopScope(raw(), "d", "token", "svc-d", cfg) {
		t.Fatal("accepted no opt-in")
	}
	cfg["enable_stop_control"] = true
	a["devices"] = []any{d, d}
	if findStopScope(raw(), "d", "token", "svc-d", cfg) {
		t.Fatal("accepted ambiguous binding")
	}
}
func TestVendorStopReadback(t *testing.T) {
	for _, tc := range []struct {
		name                                       string
		mutate, mismatch, noAuth, revoked, already bool
		wantWrites                                 int
		wantSuccess                                bool
	}{
		{"confirmed", true, false, false, false, false, 1, true}, {"unconfirmed", false, false, false, false, false, 1, false}, {"identity mismatch", true, true, false, false, false, 0, false}, {"anonymous forbidden", true, false, true, false, false, 0, false}, {"revoked", true, false, false, true, false, 0, false}, {"already stopped", false, false, false, false, true, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var writes, stopped atomic.Int32
			if tc.already {
				stopped.Store(1)
			}
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/info/name" {
					fmt.Fprintf(w, `{"uid":"%s","type":"warp3"}`, map[bool]string{true: "OTHER", false: "TEST-WARP"}[tc.mismatch])
					return
				}
				if r.URL.Path != "/evse/slots" && r.URL.Path != "/evse/stop_charging" {
					t.Error("unexpected path", r.URL.Path)
					w.WriteHeader(404)
					return
				}
				if r.Header.Get("Authorization") == "" && !tc.noAuth {
					w.Header().Set("WWW-Authenticate", `Digest realm="fixture",nonce="mock",algorithm=SHA-256,qop="auth"`)
					w.WriteHeader(401)
					return
				}
				if r.URL.Path == "/evse/stop_charging" {
					writes.Add(1)
					b, _ := io.ReadAll(r.Body)
					if r.Method != http.MethodPost || string(b) != "null" || !strings.Contains(r.Header.Get("Authorization"), `uri="/evse/stop_charging"`) {
						t.Error("wrong command")
					}
					if tc.mutate {
						stopped.Store(1)
					}
					w.WriteHeader(200)
					return
				}
				if r.Method != "GET" {
					t.Error("invalid readback method")
				}
				v := 32000
				if stopped.Load() == 1 {
					v = 0
				}
				_ = json.NewEncoder(w).Encode([]any{nil, nil, nil, nil, map[string]any{"active": true, "max_current": v}})
			}))
			defer srv.Close()
			u, _ := url.Parse(srv.URL)
			src := source{u, "user", "fake"}
			sum := sha256.Sum256([]byte("warp:TEST-WARP"))
			e := stopVendor(context.Background(), src, srv.Client(), "warp-"+hex.EncodeToString(sum[:16]), func() error {
				if tc.revoked {
					return fmt.Errorf("revoked")
				}
				return nil
			})
			if (e == nil) != tc.wantSuccess || int(writes.Load()) != tc.wantWrites {
				t.Fatalf("result=%v writes=%d", e, writes.Load())
			}
		})
	}
}
func TestCommandDedup(t *testing.T) {
	h := newHandler(sdk.ConnectorInfo{}, nil)
	if !h.reserveCommand("a", "one") || h.reserveCommand("a", "two") {
		t.Fatal("concurrent duplicate")
	}
	h.releaseCommand("a")
	if h.reserveCommand("a", "one") || !h.reserveCommand("a", "two") {
		t.Fatal("dedup")
	}
	h.releaseCommand("a")
	h.commandSeen["a\x00one"] = time.Now().Add(-3 * time.Minute)
	if !h.reserveCommand("a", "one") {
		t.Fatal("old command cache did not expire")
	}
}

type fakeSubAck struct {
	result map[string]byte
	wait   bool
	err    error
}

func (f fakeSubAck) Wait() bool                     { return f.wait }
func (f fakeSubAck) WaitTimeout(time.Duration) bool { return f.wait }
func (f fakeSubAck) Done() <-chan struct{}          { ch := make(chan struct{}); close(ch); return ch }
func (f fakeSubAck) Error() error                   { return f.err }
func (f fakeSubAck) Result() map[string]byte        { return f.result }
func TestSubscriptionGrantNotTokenSuccess(t *testing.T) {
	filter := "plugin/tinkerforge-warp-ws-local/devices/command/svc-own/+"
	for _, f := range []fakeSubAck{
		{map[string]byte{filter: 0x80}, true, nil},
		{map[string]byte{filter: 0}, true, nil},
		{map[string]byte{"other": 1}, true, nil},
		{map[string]byte{filter: 1}, false, nil},
		{map[string]byte{filter: 1}, true, fmt.Errorf("denied")},
	} {
		if subscriptionGranted(f, filter) {
			t.Fatalf("non-QoS1 grant accepted: %+v", f)
		}
	}
	// Simulate later scope sync: a retry only becomes subscribed after QoS1 SUBACK.
	if !subscriptionGranted(fakeSubAck{map[string]byte{filter: 1}, true, nil}, filter) {
		t.Fatal("later valid grant rejected")
	}
}

// The access voucher may contain a historical true flag; it is not authority
// for any new or revoked exact device binding. Only protocol bool true counts.
func TestManagedPerDeviceStopScope(t *testing.T) {
	v := map[string]any{"endpoint": "https://example.invalid", "username": "user", "password": "synthetic", "enable_stop_control": true}
	p := map[string]any{"remote_id": "warp-abc", "device_number": "warp-abc", "enable_stop_control": true}
	d := map[string]any{"id": "d", "tenant_id": "tenant", "device_number": "svc-d", "is_enabled": "enabled", "activate_flag": "active", "protocol_config": marshal(p), "voucher": marshal(map[string]any{"username": "token"})}
	other := map[string]any{"id": "other", "tenant_id": "tenant", "device_number": "svc-other", "is_enabled": "enabled", "activate_flag": "active", "protocol_config": marshal(p), "voucher": marshal(map[string]any{"username": "other-token"})}
	a := map[string]any{"tenant_id": "tenant", "voucher": marshal(v), "devices": []any{d, other}}
	raw := func() []byte { return []byte(marshal([]any{a})) }
	cfg := managedStopConfig(v, d)
	if !stopOptIn(cfg) || !findStopScope(raw(), "d", "token", "svc-d", cfg) {
		t.Fatal("valid exact device scope rejected")
	}
	callback := callbackMonitorConfig(cfg)
	if stopOptIn(callback) || value(callback, "platform_device_number") != "" {
		t.Fatal("callback can grant stop")
	}
	if callback["endpoint"] != v["endpoint"] || callback["remote_id"] != p["remote_id"] {
		t.Fatal("monitor identity changed")
	}
	for _, flag := range []any{nil, false, "true", float64(1), map[string]any{"value": true}} {
		q := clone(p)
		if flag == nil {
			delete(q, "enable_stop_control")
		} else {
			q["enable_stop_control"] = flag
		}
		d["protocol_config"] = marshal(q)
		current := managedStopConfig(v, d)
		if stopOptIn(current) || !stopOptIn(managedStopConfig(v, other)) {
			t.Fatal("global or other binding inherited")
		}
		if findStopScope(raw(), "d", "token", "svc-d", cfg) {
			t.Fatal("old generation still authorizes revoked per-device stop")
		}
		if findStopScope(raw(), "d", "token", "svc-d", current) {
			t.Fatal("optout or malformed device authorized")
		}
	}
}
