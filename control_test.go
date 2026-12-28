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

const fixtureTenant = "abcdef12"
const fixtureAccess = "10000000-0000-0000-0000-000000000001"
const fixtureDevice = "20000000-0000-0000-0000-000000000001"
const fixtureOther = "20000000-0000-0000-0000-000000000002"
const fixtureRemote = "warp-0123456789abcdef0123456789abcdef"

func fixtureNumber(remote string) string {
	sum := sha256.Sum256([]byte(fixtureTenant + ":" + fixtureAccess + ":" + remote))
	return "svc-" + hex.EncodeToString(sum[:16])
}
func fixtureBinding(id, remote, token, state string, protocol map[string]any) map[string]any {
	return map[string]any{"id": id, "tenant_id": fixtureTenant, "service_access_id": fixtureAccess, "device_number": fixtureNumber(remote), "is_enabled": state, "activate_flag": "active", "protocol_config": marshal(protocol), "voucher": marshal(map[string]any{"username": token})}
}
func fixtureParent(v map[string]any, ds ...any) map[string]any {
	return map[string]any{"id": fixtureAccess, "tenant_id": fixtureTenant, "voucher": marshal(v), "devices": ds}
}
func TestStopScope(t *testing.T) {
	v := map[string]any{"endpoint": "https://example.invalid", "username": "user", "password": "fake", "enable_stop_control": true}
	p := map[string]any{"remote_id": fixtureRemote, "device_number": fixtureRemote, "enable_stop_control": true}
	d := fixtureBinding(fixtureDevice, fixtureRemote, "token", "enabled", p)
	a := fixtureParent(v, d)
	number := fixtureNumber(fixtureRemote)
	if number != "svc-a93db53f900eea967492d53247c13106" {
		t.Fatal("independent stock hash mismatch")
	}
	cfg := managedStopConfig(a, v, d)
	raw := func() []byte { return []byte(marshal([]any{a})) }
	if !findStopScope(raw(), fixtureDevice, "token", number, cfg) {
		t.Fatal("valid scope rejected")
	}
	for _, k := range []string{"tenant_id", "service_access_id", "device_number", "is_enabled", "activate_flag", "voucher", "protocol_config"} {
		old := d[k]
		d[k] = "other"
		if findStopScope(raw(), fixtureDevice, "token", number, cfg) {
			t.Fatalf("accepted %s mismatch", k)
		}
		d[k] = old
	}
	for _, k := range []string{"tenant_id", "id", "voucher"} {
		old := a[k]
		a[k] = "other"
		if findStopScope(raw(), fixtureDevice, "token", number, cfg) {
			t.Fatalf("accepted parent %s mismatch", k)
		}
		a[k] = old
	}
	if findStopScope(raw(), fixtureDevice, "wrong", number, cfg) {
		t.Fatal("accepted wrong token")
	}
	cfg["enable_stop_control"] = false
	if findStopScope(raw(), fixtureDevice, "token", number, cfg) {
		t.Fatal("accepted no opt-in")
	}
	cfg["enable_stop_control"] = true
	a["devices"] = []any{d, d}
	if findStopScope(raw(), fixtureDevice, "token", number, cfg) {
		t.Fatal("accepted ambiguous binding")
	}
	a["devices"] = []any{d}
	duplicateParent := fixtureParent(v)
	if findStopScope([]byte(marshal([]any{a, duplicateParent})), fixtureDevice, "token", number, cfg) {
		t.Fatal("duplicate parent accepted")
	}
	other := clone(d)
	other["id"] = fixtureOther
	a["devices"] = []any{d, other}
	if findStopScope(raw(), fixtureDevice, "token", number, cfg) {
		t.Fatal("duplicate platform number accepted")
	}
	a["devices"] = []any{d}
	for _, malformed := range []string{
		`{"remote_id":"` + fixtureRemote + `","device_number":"` + fixtureRemote + `","enable_stop_control":false,"enable_stop_control":true}`,
		`{"remote_id":"` + fixtureRemote + `","device_number":"` + fixtureRemote + `","enable_stop_control":true,"Enable_Stop_Control":false}`,
		marshal(p) + "{}", marshal(p)[:len(marshal(p))-1],
	} {
		d["protocol_config"] = malformed
		if stopOptIn(managedStopConfig(a, v, d)) || findStopScope(raw(), fixtureDevice, "token", number, cfg) {
			t.Fatal("ambiguous protocol granted")
		}
	}
	d["protocol_config"] = marshal(p)
	if findStopScope([]byte(strings.Replace(string(raw()), `"tenant_id":"`+fixtureTenant+`"`, `"tenant_id":"other","tenant_id":"`+fixtureTenant+`"`, 1)), fixtureDevice, "token", number, cfg) {
		t.Fatal("duplicate outer grant")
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
	v := map[string]any{"endpoint": "https://example.invalid", "username": "user", "password": "synthetic", "enable_stop_control": true, "managed_stop_scope": "forged"}
	p := map[string]any{"remote_id": fixtureRemote, "device_number": fixtureRemote, "enable_stop_control": true}
	d := fixtureBinding(fixtureDevice, fixtureRemote, "token", "enabled", p)
	otherRemote := "warp-1123456789abcdef0123456789abcdef"
	other := fixtureBinding(fixtureOther, otherRemote, "other-token", "enabled", map[string]any{"remote_id": otherRemote, "device_number": otherRemote, "enable_stop_control": true})
	a := fixtureParent(v, d, other)
	raw := func() []byte { return []byte(marshal([]any{a})) }
	number := fixtureNumber(fixtureRemote)
	cfg := managedStopConfig(a, v, d)
	if !stopOptIn(cfg) || !findStopScope(raw(), fixtureDevice, "token", number, cfg) {
		t.Fatal("valid exact device scope rejected")
	}
	callback := callbackMonitorConfig(cfg)
	if stopOptIn(callback) || value(callback, "platform_device_number") != "" || value(callback, "managed_stop_scope") != "" {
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
		current := managedStopConfig(a, v, d)
		if stopOptIn(current) || !stopOptIn(managedStopConfig(a, v, other)) || value(current, "managed_stop_scope") != "" {
			t.Fatal("global or other binding inherited")
		}
		if findStopScope(raw(), fixtureDevice, "token", number, cfg) || findStopScope(raw(), fixtureDevice, "token", number, current) {
			t.Fatal("revoked or malformed device authorized")
		}
	}
}

func TestStopScopeStrictNativeInputs(t *testing.T) {
	v := map[string]any{"endpoint": "https://example.invalid", "username": "user", "password": "fixture"}
	p := map[string]any{"remote_id": fixtureRemote, "device_number": fixtureRemote, "enable_stop_control": true}
	d := fixtureBinding(fixtureDevice, fixtureRemote, "token", "enabled", p)
	a := fixtureParent(v, d)
	cfg := managedStopConfig(a, v, d)
	number := fixtureNumber(fixtureRemote)
	for _, tc := range []struct {
		key   string
		value any
	}{
		{"device_number", "svc-00000000000000000000000000000000"},
		{"service_access_id", "30000000-0000-0000-0000-000000000001"},
		{"protocol_config", p}, // stock managed contract is a serialized JSON string
		{"protocol_config", marshal(map[string]any{"remote_id": "warp-1123456789abcdef0123456789abcdef", "device_number": fixtureRemote, "enable_stop_control": true})},
		{"voucher", `{"username":"token","username":"other"}`},
		{"voucher", `{"username":"token","password":null}`},
		{"voucher", `{"username":"token","password":true}`},
	} {
		old := d[tc.key]
		d[tc.key] = tc.value
		if stopOptIn(managedStopConfig(a, v, d)) || findStopScope([]byte(marshal([]any{a})), fixtureDevice, "token", number, cfg) {
			t.Fatalf("malformed %s granted", tc.key)
		}
		d[tc.key] = old
	}
}
