package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	mqtt "github.com/eclipse/paho.mqtt.golang"
	sdk "github.com/thingspanel/device-connector-sdk-go"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestStopControlMQTTWire(t *testing.T) {
	bin, e := exec.LookPath("mosquitto")
	if e != nil {
		t.Skip("mosquitto not available")
	}
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	addr := l.Addr().String()
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	conf := filepath.Join(t.TempDir(), "broker.conf")
	if e = os.WriteFile(conf, []byte(fmt.Sprintf("listener %d 127.0.0.1\nallow_anonymous true\npersistence false\n", port)), 0600); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "-c", conf)
	if e = cmd.Start(); e != nil {
		t.Fatal(e)
	}
	defer func() { cancel(); _ = cmd.Wait() }()
	for i := 0; i < 100; i++ {
		c, e := net.DialTimeout("tcp", addr, 100*time.Millisecond)
		if e == nil {
			c.Close()
			break
		}
		if i == 99 {
			t.Fatal("broker startup")
		}
		time.Sleep(30 * time.Millisecond)
	}
	mk := func(id string) mqtt.Client {
		c := mqtt.NewClient(mqtt.NewClientOptions().AddBroker("tcp://" + addr).SetClientID(id).SetUsername("token").SetCleanSession(true).SetAutoReconnect(false))
		tok := c.Connect()
		if !tok.WaitTimeout(3*time.Second) || tok.Error() != nil {
			t.Fatal("MQTT connection")
		}
		return c
	}
	sub := mk("fixture-sender")
	defer sub.Disconnect(100)
	device := mk("fixture-device")
	defer device.Disconnect(100)
	acks := make(chan string, 16)
	tok := sub.Subscribe("devices/command/response/+", 1, func(_ mqtt.Client, m mqtt.Message) { acks <- m.Topic() + " " + string(m.Payload()) })
	if !tok.WaitTimeout(3*time.Second) || tok.Error() != nil {
		t.Fatal("ACK subscribe")
	}
	var stopped, writes, revoked atomic.Int32
	vendor := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/info/name" {
			fmt.Fprint(w, `{"uid":"WIRE","type":"warp4"}`)
			return
		}
		if r.Header.Get("Authorization") == "" {
			w.Header().Set("WWW-Authenticate", `Digest realm="fixture",nonce="wire",algorithm=SHA-256,qop="auth"`)
			w.WriteHeader(401)
			return
		}
		if r.URL.Path == "/evse/stop_charging" {
			if r.Method != "POST" {
				t.Error("non-POST write")
			}
			writes.Add(1)
			stopped.Store(1)
			w.WriteHeader(200)
			return
		}
		if r.URL.Path != "/evse/slots" || r.Method != "GET" {
			t.Error("wrong upstream path")
			w.WriteHeader(404)
			return
		}
		n := 32000
		if stopped.Load() > 0 {
			n = 0
		}
		_ = json.NewEncoder(w).Encode([]any{nil, nil, nil, nil, map[string]any{"active": true, "max_current": n}})
	}))
	defer vendor.Close()
	v := map[string]any{"endpoint": vendor.URL, "username": "user", "password": "fake", "enable_stop_control": true}
	sum := sha256.Sum256([]byte("warp:WIRE"))
	remote := "warp-" + hex.EncodeToString(sum[:16])
	p := map[string]any{"remote_id": remote, "device_number": remote, "enable_stop_control": true}
	cfg := clone(v)
	cfg["remote_id"] = remote
	cfg["device_number"] = remote
	cfg["platform_device_number"] = "svc-own"
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/plugin/service/access/list" || r.Header.Get("Authorization") != "Bearer synthetic-runtime" {
			t.Error("unexpected SDK authentication")
			w.WriteHeader(403)
			return
		}
		state := "enabled"
		if revoked.Load() > 0 {
			state = "disabled"
		}
		d := map[string]any{"id": "device-own", "tenant_id": "tenant", "device_number": "svc-own", "is_enabled": state, "activate_flag": "active", "protocol_config": marshal(p), "voucher": marshal(map[string]any{"username": "token"})}
		a := map[string]any{"tenant_id": "tenant", "voucher": marshal(v), "devices": []any{d}}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{a}})
	}))
	defer backend.Close()
	info := sdk.ConnectorInfo{ServiceIdentifier: "tinkerforge-warp-ws-local", BackendURL: backend.URL, RuntimeToken: "synthetic-runtime"}
	h := newHandler(info, allowLoop(t))
	h.controlHTTPClient = func(context.Context, source, []*net.IPNet) (*http.Client, error) { return vendor.Client(), nil }
	h.bound["device-own"] = &binding{cfg: cfg, token: "token"}
	if !h.subscribeStop(ctx, "device-own", "token", device) {
		t.Fatal("exact command subscription not granted")
	}
	send := func(num, id, body string, retain bool) {
		t.Helper()
		tok := sub.Publish(commandPrefix+num+"/"+id, 1, retain, body)
		if !tok.WaitTimeout(2*time.Second) || tok.Error() != nil {
			t.Fatal("command send")
		}
	}
	wait := func(id string, result int) {
		t.Helper()
		select {
		case a := <-acks:
			want := fmt.Sprintf("devices/command/response/%s ", id)
			if len(a) < len(want) || a[:len(want)] != want {
				t.Fatalf("wrong ACK %q", a)
			}
			var payload map[string]any
			if json.Unmarshal([]byte(a[len(want):]), &payload) != nil || payload["result"] != float64(result) {
				t.Fatalf("ACK mismatch %q", a)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("ACK timeout")
		}
	}
	noAck := func() {
		t.Helper()
		select {
		case a := <-acks:
			t.Fatalf("unexpected ACK %s", a)
		case <-time.After(300 * time.Millisecond):
		}
	}
	id1 := "00000000-0000-0000-0000-000000000001"
	id2 := "00000000-0000-0000-0000-000000000002"
	id3 := "00000000-0000-0000-0000-000000000003"
	send("svc-other", id1, `{"method":"stop_charging"}`, false)
	noAck()
	send("svc-own", id1, `{"method":"start_charging"}`, false)
	wait(id1, 1)
	send("svc-own", id2, `{"method":"stop_charging","params":{}}`, false)
	wait(id2, 0)
	send("svc-own", id2, `{"method":"stop_charging"}`, false)
	noAck()
	revoked.Store(1)
	send("svc-own", id3, `{"method":"stop_charging"}`, false)
	wait(id3, 1)
	if writes.Load() != 1 {
		t.Fatalf("wire writes=%d", writes.Load())
	}
}
