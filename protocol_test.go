package main

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	sdk "github.com/thingspanel/device-connector-sdk-go"
)

func allowLoop(t *testing.T) []*net.IPNet {
	t.Helper()
	a, e := parseCIDRs("127.0.0.1/32", true)
	if e != nil {
		t.Fatal(e)
	}
	return a
}
func digestOK(v, uri, user, pass string) bool {
	if !strings.HasPrefix(v, "Digest ") {
		return false
	}
	p := map[string]string{}
	for _, m := range paramRE.FindAllStringSubmatch(v[7:], -1) {
		if m[2] != "" {
			p[m[1]] = m[2]
		} else {
			p[m[1]] = m[3]
		}
	}
	hash := func(s string) string { x := md5.Sum([]byte(s)); return hex.EncodeToString(x[:]) }
	return p["username"] == user && p["uri"] == uri && p["nonce"] == "synthetic-nonce" && p["realm"] == "local-warp" && p["qop"] == "auth" && p["response"] == hash(hash(user+":local-warp:"+pass)+":synthetic-nonce:"+p["nc"]+":"+p["cnonce"]+":auth:"+hash("GET:"+uri))
}

type mockOptions struct {
	typ, uid, model, user, pass string
	features                    []string
	events                      []any
	fail                        *atomic.Bool
}

func evt(topic string, payload any) any { return map[string]any{"topic": topic, "payload": payload} }
func mockWarp(t *testing.T, o mockOptions) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Error("unexpected upstream non-GET")
			w.WriteHeader(405)
			return
		}
		if o.fail != nil && o.fail.Load() {
			w.WriteHeader(503)
			return
		}
		if o.user != "" && !digestOK(r.Header.Get("Authorization"), r.URL.RequestURI(), o.user, o.pass) {
			w.Header().Set("WWW-Authenticate", `Digest realm="local-warp", nonce="synthetic-nonce", algorithm=MD5, qop="auth,auth-int"`)
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/info/name":
			json.NewEncoder(w).Encode(map[string]any{"uid": o.uid, "type": o.typ, "name": o.model, "display_type": o.model})
		case "/info/features":
			if o.features == nil {
				json.NewEncoder(w).Encode([]string{})
			} else {
				json.NewEncoder(w).Encode(o.features)
			}
		case "/ws":
			up := websocket.Upgrader{}
			c, e := up.Upgrade(w, r, nil)
			if e != nil {
				return
			}
			defer c.Close()
			// Multiple consecutive JSON objects in one text frame, matching vendor WS.
			var b strings.Builder
			enc := json.NewEncoder(&b)
			for _, e := range o.events {
				enc.Encode(e)
			}
			c.WriteMessage(websocket.TextMessage, []byte(b.String()))
			c.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, "fixture complete"), time.Now().Add(time.Second))
		default:
			t.Error("unexpected endpoint", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
}
func fixture(t *testing.T, typ, variant, uid string, fail *atomic.Bool) *httptest.Server {
	base := []any{evt("evse/state", map[string]any{"iec61851_state": 2}), evt("evse/external_current", map[string]any{"current": 6000}), evt("evse/user_current", map[string]any{"current": 0}), evt("evse/user_enabled", map[string]any{"enabled": false}), evt("charge_tracker/current_charge", map[string]any{"authorization_info": map[string]any{"tag_id": "private-tag"}})}
	var f []string
	if variant == "Pro" {
		if typ == "warp" || typ == "warp2" {
			f = []string{"meter", "meter_all_values"}
			base = append(base, evt("meter/values", map[string]any{"power": -125, "energy_abs": 3.5, "energy_rel": 0}), evt("meter/all_values", []any{230, 231, 232, 0, 5, 6}))
		} else {
			f = []string{"meters"}
			base = append(base, evt("meters/0/value_ids", []int{209, 74, 13, 1, 17}), evt("meters/0/values", []any{3.5, -125, 0, 230, nil}), evt("meters/1/value_ids", []int{74}), evt("meters/1/values", []int{9999}), evt("meter/values", map[string]any{"power": 777}))
		}
	}
	if typ == "warp3" || typ == "warp4" {
		f = append(f, "phase_switch")
		base = append(base, evt("power_manager/low_level_state", map[string]any{"is_3phase": true}))
	}
	if typ == "warp4" && variant == "Pro" {
		f = append(f, "iso15118")
		base = append(base, evt("ev/state", map[string]any{"soc": 0, "mac": "private-mac"}))
	}
	return mockWarp(t, mockOptions{typ: typ, uid: uid, model: typ + " " + variant, user: "fixture-user", pass: "fixture-pass", features: f, events: base, fail: fail})
}
func configFor(raw string) map[string]any {
	return map[string]any{"endpoint": raw, "username": "fixture-user", "password": "fixture-pass", "interval_seconds": 5, "timeout_seconds": 2}
}
func TestAllWarpModels(t *testing.T) {
	for _, typ := range []string{"warp", "warp2", "warp3", "warp4"} {
		for _, variant := range []string{"Smart", "Pro"} {
			t.Run(typ+"-"+variant, func(t *testing.T) {
				s := fixture(t, typ, variant, "id-"+typ+"-"+variant, nil)
				defer s.Close()
				c, e := parseConfig(configFor(s.URL))
				if e != nil {
					t.Fatal(e)
				}
				v, e := collect(context.Background(), c, allowLoop(t))
				if e != nil {
					t.Fatal(e)
				}
				if !strings.HasPrefix(v.remoteID, "warp-") || v.values["iec61851_state_raw"] != float64(2) || v.values["configured_user_current_a"] != float64(0) || v.values["user_enabled"] != false {
					t.Fatal("status or zero lost")
				}
				if variant == "Pro" {
					if v.values["active_power_w"] != float64(-125) || v.values["import_energy_kwh"] != 3.5 || v.values["current_l1_a"] != float64(0) {
						t.Fatal("meter mapping")
					}
				} else if _, ok := v.values["active_power_w"]; ok {
					t.Fatal("invented meter")
				}
				if typ == "warp4" && variant == "Pro" {
					if v.values["vehicle_soc_pct"] != float64(0) {
						t.Fatal("zero SOC lost")
					}
				}
				payload := marshal(v.values)
				if strings.Contains(payload, "private-") || strings.Contains(payload, "fixture-pass") {
					t.Fatal("credential or vehicle identifier leak")
				}
			})
		}
	}
}
func TestSeparateEnergyManager(t *testing.T) {
	for _, variant := range []string{"Smart", "Pro"} {
		t.Run(variant, func(t *testing.T) {
			charger := fixture(t, "warp2", variant, "charger", nil)
			defer charger.Close()
			pm := mockWarp(t, mockOptions{typ: "wem", uid: "manager", model: "WEM", user: "manager-user", pass: "manager-pass", events: []any{evt("evse/state", map[string]any{"iec61851_state": 99}), evt("meter/values", map[string]any{"power": 9999}), evt("power_manager/state", map[string]any{"external_control": 1}), evt("power_manager/low_level_state", map[string]any{"is_3phase": false})}})
			defer pm.Close()
			cfg := configFor(charger.URL)
			cfg["energy_manager_endpoint"] = pm.URL
			cfg["energy_manager_username"] = "manager-user"
			cfg["energy_manager_password"] = "manager-pass"
			c, e := parseConfig(cfg)
			if e != nil {
				t.Fatal(e)
			}
			s, e := collect(context.Background(), c, allowLoop(t))
			if e != nil {
				t.Fatal(e)
			}
			if s.values["iec61851_state_raw"] != float64(2) || s.values["pm_active_phases"] != 1 || s.values["pm_external_control_raw"] != float64(1) || s.values["active_power_w"] == float64(9999) {
				t.Fatal("role isolation")
			}
			cfg["energy_manager_password"] = "wrong"
			c, _ = parseConfig(cfg)
			if _, e = collect(context.Background(), c, allowLoop(t)); e == nil {
				t.Fatal("manager wrong credential accepted")
			}
		})
	}
}
func TestRejectMalformedAndUnauthorized(t *testing.T) {
	a := allowLoop(t)
	for _, ev := range [][]any{
		{evt("evse/state", map[string]any{"iec61851_state": nil})},
		{evt("evse/state", map[string]any{"iec61851_state": 2}), evt("meters/0/value_ids", []int{74, 74}), evt("meters/0/values", []int{1, 2})},
		{evt("evse/state", map[string]any{"iec61851_state": 2}), evt("meters/0/value_ids", []int{74, 209}), evt("meters/0/values", []int{1})},
		{evt("evse/state", map[string]any{"iec61851_state": 2}), evt("meters/1/value_ids", []int{74}), evt("meters/1/values", []int{1})},
	} {
		s := mockWarp(t, mockOptions{typ: "warp3", uid: "bad", features: []string{"meters"}, events: ev})
		c, _ := parseConfig(map[string]any{"endpoint": s.URL, "timeout_seconds": 2})
		if _, e := collect(context.Background(), c, a); e == nil {
			t.Fatal("invalid snapshot accepted")
		}
		s.Close()
	}
	s := fixture(t, "warp4", "Pro", "valid", nil)
	defer s.Close()
	cfg := configFor(s.URL)
	cfg["password"] = "bad"
	c, _ := parseConfig(cfg)
	if _, e := collect(context.Background(), c, a); e == nil {
		t.Fatal("wrong digest accepted")
	}
	c, _ = parseConfig(configFor(s.URL))
	forbidden, _ := parseCIDRs("192.0.2.1/32", true)
	if _, e := collect(context.Background(), c, forbidden); e == nil {
		t.Fatal("allowlist bypass")
	}
	if _, e := parseConfig(map[string]any{"endpoint": "http://user:pass@127.0.0.1"}); e == nil {
		t.Fatal("URL credentials accepted")
	}
	if _, e := authDigest(`Basic realm="x"`, "u", "p", "/ws"); e == nil {
		t.Fatal("basic accepted")
	}
}
func TestSDKDiscoveryAndForm(t *testing.T) {
	s := fixture(t, "warp2", "Pro", "device", nil)
	defer s.Close()
	h := newHandler(sdk.ConnectorInfo{}, allowLoop(t))
	defer h.clearBindings()
	server := httptest.NewServer(sdk.NewServer(sdk.ConnectorInfo{ServiceIdentifier: "tinkerforge-warp-ws-local", InstanceID: "test"}, h))
	defer server.Close()
	get := func(path string) string {
		r, e := http.Get(server.URL + path)
		if e != nil {
			t.Fatal(e)
		}
		defer r.Body.Close()
		b, e := io.ReadAll(r.Body)
		if e != nil {
			t.Fatal(e)
		}
		return string(b)
	}
	if !strings.Contains(get("/health"), "ok") || !strings.Contains(get("/api/v1/form/config"), "energy_manager_password") || !strings.Contains(get("/api/v1/form/config?form_type=CFG"), "remote_id") {
		t.Fatal("SDK form/health")
	}
	v := marshal(configFor(s.URL))
	result, e := h.ListDevices(context.Background(), sdk.DeviceListRequest{Voucher: v, Page: 1})
	if e != nil || len(result.List) != 1 {
		t.Fatal(e)
	}
	d := result.List[0]
	var p map[string]string
	json.Unmarshal([]byte(d.ProtocolConfig), &p)
	if p["device_number"] != d.DeviceNumber || p["remote_id"] != d.DeviceNumber {
		t.Fatal("original discovery identity mismatch")
	}
	out := get("/api/v1/plugin/device/list?voucher=" + url.QueryEscape(v) + "&page=1")
	if !strings.Contains(out, d.DeviceNumber) || strings.Contains(out, "fixture-pass") {
		t.Fatal("SDK discovery leak")
	}
	if strings.Contains(get("/api/v1/plugin/device/list?voucher="+url.QueryEscape(v)+"&page=2"), "device_name") {
		t.Fatal("pagination")
	}
	r, e := http.Post(server.URL+"/api/v1/device/command", "application/json", strings.NewReader(`{"device_id":"test","command":{"set":1}}`))
	if e != nil {
		t.Fatal(e)
	}
	defer r.Body.Close()
	if r.StatusCode < 300 {
		t.Fatal("write command accepted")
	}
}

type lifeEvent struct {
	id, token string
	online    bool
}

func TestMockPlatformLifecycle(t *testing.T) {
	var fail atomic.Bool
	s := fixture(t, "warp4", "Pro", "stable", &fail)
	defer s.Close()
	cfg := configFor(s.URL)
	c, _ := parseConfig(cfg)
	contextSample, e := collect(context.Background(), c, allowLoop(t))
	if e != nil {
		t.Fatal(e)
	}
	var mu sync.Mutex
	token := "token-A"
	present := true
	platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer runtime-only" || r.URL.Path != "/api/v1/plugin/service/access/list" {
			w.WriteHeader(403)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		devices := []map[string]any{}
		if present {
			devices = append(devices, map[string]any{"id": "bound", "device_number": "namespaced", "protocol_config": map[string]any{"remote_id": contextSample.remoteID, "device_number": contextSample.remoteID, "endpoint": "http://169.254.169.254"}, "voucher": map[string]any{"username": token}})
		}
		json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{{"voucher": cfg, "devices": devices}}})
	}))
	defer platform.Close()
	info := sdk.ConnectorInfo{ServiceIdentifier: "tinkerforge-warp-ws-local", RuntimeToken: "runtime-only", BackendURL: platform.URL}
	h := newHandler(info, allowLoop(t))
	defer h.clearBindings()
	cl := sdk.NewPlatformClient(info, nil)
	got := make(chan lifeEvent, 20)
	h.sink = func(id, token string, s *sample) error { got <- lifeEvent{id, token, s != nil}; return nil }
	expect := func(token string, online bool) {
		select {
		case v := <-got:
			if v.id != "bound" || v.token != token || v.online != online {
				t.Fatal(v)
			}
		case <-time.After(8 * time.Second):
			t.Fatal("missing lifecycle event")
		}
	}
	if e := reconcileOnce(context.Background(), cl, h); e != nil {
		t.Fatal(e)
	}
	b, _ := h.snapshot()
	if value(b["bound"], "device_number") != contextSample.remoteID || value(b["bound"], "endpoint") != s.URL {
		t.Fatal("identity or voucher precedence")
	}
	expect("token-A", true)
	fail.Store(true)
	expect("token-A", false)
	fail.Store(false)
	expect("token-A", true)
	mu.Lock()
	token = "token-B"
	mu.Unlock()
	if e := reconcileOnce(context.Background(), cl, h); e != nil {
		t.Fatal(e)
	}
	expect("token-B", true)
	mu.Lock()
	present = false
	mu.Unlock()
	if e := reconcileOnce(context.Background(), cl, h); e != nil {
		t.Fatal(e)
	}
	if b, _ := h.snapshot(); len(b) != 0 {
		t.Fatal("unbind left worker")
	}
	select {
	case <-got:
		t.Fatal("publish after unbind")
	case <-time.After(5200 * time.Millisecond):
	}
}
func TestDigestVector(t *testing.T) {
	// RFC 2617 known legacy vector, no qop test specifically verifies the legacy branch is deterministic.
	v, e := authDigest(`Digest realm="testrealm@host.com", nonce="dcd98b7102dd2f0e8b11d0f600bfb0c093"`, "Mufasa", "Circle Of Life", "/dir/index.html")
	if e != nil || !strings.Contains(v, fmt.Sprintf("response=%q", "670fd8c2df070c60b045671b8b24ff02")) {
		t.Fatal("digest vector", e)
	}
}

func TestMeterIndexAndNullOmission(t *testing.T) {
	s := mockWarp(t, mockOptions{typ: "warp4", uid: "selected", features: []string{"meters", "iso15118"}, events: []any{
		evt("evse/state", map[string]any{"iec61851_state": 0}),
		evt("meters/0/value_ids", []int{74}), evt("meters/0/values", []int{9999}),
		evt("meters/2/value_ids", []int{74, 209, 13, 1}), evt("meters/2/values", []any{0, 0, nil, 230}),
		evt("ev/state", map[string]any{"soc": nil, "mac": "do-not-publish"}),
	}})
	defer s.Close()
	c, e := parseConfig(map[string]any{"endpoint": s.URL, "meter_index": 2})
	if e != nil {
		t.Fatal(e)
	}
	v, e := collect(context.Background(), c, allowLoop(t))
	if e != nil {
		t.Fatal(e)
	}
	if v.values["active_power_w"] != float64(0) || v.values["import_energy_kwh"] != float64(0) || v.values["voltage_l1_v"] != float64(230) {
		t.Fatal("selection/zero lost")
	}
	if _, ok := v.values["current_l1_a"]; ok {
		t.Fatal("null current invented")
	}
	if _, ok := v.values["vehicle_soc_pct"]; ok {
		t.Fatal("null SOC invented")
	}
}
func TestRedirectAndTLSFailClosed(t *testing.T) {
	var visited atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { visited.Add(1); w.WriteHeader(200) }))
	defer target.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, 302) }))
	defer redirect.Close()
	c, _ := parseConfig(map[string]any{"endpoint": redirect.URL})
	if _, e := collect(context.Background(), c, allowLoop(t)); e == nil || visited.Load() != 0 {
		t.Fatal("redirect followed")
	}
	tlsServer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { visited.Add(1); w.WriteHeader(200) }))
	defer tlsServer.Close()
	c, _ = parseConfig(map[string]any{"endpoint": tlsServer.URL})
	if _, e := collect(context.Background(), c, allowLoop(t)); e == nil {
		t.Fatal("untrusted TLS accepted")
	}
}
