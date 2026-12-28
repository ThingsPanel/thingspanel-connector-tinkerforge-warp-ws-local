package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	sdk "github.com/thingspanel/device-connector-sdk-go"
)

const commandPrefix = "plugin/tinkerforge-warp-ws-local/devices/command/"

var commandIDRE = regexp.MustCompile("^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$")
var platformNumberRE = regexp.MustCompile("^svc-[0-9a-f]{32}$")
var nativeUUIDRE = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")
var nativeTenantRE = regexp.MustCompile("^[0-9a-f]{8}$")
var warpRemoteRE = regexp.MustCompile("^warp-[0-9a-f]{32}$")

func nativeStopBinding(access, dev, protocol map[string]any) (string, bool) {
	tenant, aid, id := rawSecret(access, "tenant_id"), rawSecret(access, "id"), rawSecret(dev, "id")
	external := rawSecret(protocol, "remote_id")
	if !(nativeTenantRE.MatchString(tenant) || nativeUUIDRE.MatchString(tenant)) ||
		!nativeUUIDRE.MatchString(aid) || !nativeUUIDRE.MatchString(id) ||
		rawSecret(dev, "tenant_id") != tenant || rawSecret(dev, "service_access_id") != aid ||
		rawSecret(dev, "is_enabled") != "enabled" || rawSecret(dev, "activate_flag") != "active" ||
		!warpRemoteRE.MatchString(external) || rawSecret(protocol, "device_number") != external {
		return "", false
	}
	digest := sha256.Sum256([]byte(tenant + ":" + aid + ":" + external))
	if rawSecret(dev, "device_number") != "svc-"+hex.EncodeToString(digest[:16]) {
		return "", false
	}
	if _, ok := strictObject(access["voucher"]); !ok {
		return "", false
	}
	tok, ok := strictObject(dev["voucher"])
	if !ok || rawSecret(tok, "username") == "" {
		return "", false
	}
	if p, exists := tok["password"]; exists && p != "" {
		return "", false
	}
	return tenant + ":" + aid + ":" + id, true
}

func stopOptIn(cfg map[string]any) bool { v, ok := cfg["enable_stop_control"].(bool); return ok && v }

// Exact top-level method with optional empty params only; duplicate keys and trailing bytes are forbidden.
func strictStop(raw []byte) bool {
	if len(raw) > 512 {
		return false
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	v, e := d.Token()
	if e != nil || v != json.Delim('{') {
		return false
	}
	seen := map[string]bool{}
	for d.More() {
		v, e = d.Token()
		if e != nil {
			return false
		}
		k, ok := v.(string)
		if !ok || seen[k] {
			return false
		}
		seen[k] = true
		switch k {
		case "method":
			var m string
			if d.Decode(&m) != nil || m != "stop_charging" {
				return false
			}
		case "params":
			v, e = d.Token()
			if e != nil || v != json.Delim('{') || d.More() {
				return false
			}
			v, e = d.Token()
			if e != nil || v != json.Delim('}') {
				return false
			}
		default:
			return false
		}
	}
	v, e = d.Token()
	if e != nil || v != json.Delim('}') || !seen["method"] {
		return false
	}
	_, e = d.Token()
	return e == io.EOF
}

// Uses fresh authenticated platform list, never an unauthenticated SDK callback as authority.
func findStopScope(raw []byte, id, token, number string, local map[string]any) bool {
	if !stopOptIn(local) || !platformNumberRE.MatchString(number) {
		return false
	}
	var accesses []map[string]any
	if !strictJSON(raw) || json.Unmarshal(raw, &accesses) != nil {
		return false
	}
	counts := bindingCounts(accesses)
	matches := 0
	for _, a := range accesses {
		tenant := value(a, "tenant_id")
		ds, _ := a["devices"].([]any)
		for _, item := range ds {
			dev, ok := item.(map[string]any)
			if !ok {
				continue
			}
			if rawSecret(dev, "device_number") == number && rawSecret(dev, "id") != id {
				return false
			}
			if rawSecret(dev, "id") != id {
				continue
			}
			matches++
			if !counts.unique(a, dev) {
				return false
			}
			if tenant == "" || value(dev, "tenant_id") != tenant || value(dev, "device_number") != number || value(dev, "is_enabled") != "enabled" || value(dev, "activate_flag") != "active" {
				return false
			}
			tok, ok := strictObject(dev["voucher"])
			if !ok {
				return false
			}
			if rawSecret(tok, "username") != token || rawSecret(tok, "password") != "" {
				return false
			}
			cfg := managedStopConfig(a, parseMap(a["voucher"]), dev)
			if !stopOptIn(cfg) || !sameConfig(cfg, local) {
				return false
			}
		}
	}
	return matches == 1
}

func (h *handler) localStopScope(id, token string) (map[string]any, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	b := h.bound[id]
	if b == nil || b.token != token || !stopOptIn(b.cfg) {
		return nil, false
	}
	return clone(b.cfg), true
}

func (h *handler) reserveCommand(id, messageID string) bool {
	h.controlMu.Lock()
	defer h.controlMu.Unlock()
	now := time.Now()
	for k, v := range h.commandSeen {
		if now.Sub(v) > 2*time.Minute {
			delete(h.commandSeen, k)
		}
	}
	k := id + "\x00" + messageID
	if _, ok := h.commandSeen[k]; ok || h.commandBusy[id] || len(h.commandSeen) >= 4096 {
		return false
	}
	h.commandSeen[k] = now
	h.commandBusy[id] = true
	return true
}

func (h *handler) releaseCommand(id string) {
	h.controlMu.Lock()
	delete(h.commandBusy, id)
	h.controlMu.Unlock()
}

// A successful SUBACK packet can still carry 0x80 (denied) without Token.Error.
// Do not mark subscribed until exact QoS 1 grant, and retry on later telemetry loop.
func subscriptionGranted(t mqtt.Token, filter string) bool {
	if !t.WaitTimeout(2*time.Second) || t.Error() != nil {
		return false
	}
	r, ok := t.(interface{ Result() map[string]byte })
	if !ok {
		return false
	}
	qos, exists := r.Result()[filter]
	return exists && qos == 1
}
func (h *handler) subscribeStop(ctx context.Context, id, token string, cl mqtt.Client) bool {
	if h.info.ServiceIdentifier != "tinkerforge-warp-ws-local" || h.info.BackendURL == "" {
		return true
	}
	cfg, ok := h.localStopScope(id, token)
	if !ok {
		return true
	}
	number := value(cfg, "platform_device_number")
	if !platformNumberRE.MatchString(number) {
		return false
	}
	prefix := commandPrefix + number + "/"
	var granted atomic.Bool
	filter := prefix + "+"
	t := cl.Subscribe(filter, 1, func(c mqtt.Client, m mqtt.Message) {
		topic := m.Topic()
		mid := strings.TrimPrefix(topic, prefix)
		if !granted.Load() || ctx.Err() != nil || m.Retained() || m.Duplicate() || !strings.HasPrefix(topic, prefix) || !commandIDRE.MatchString(mid) || !h.reserveCommand(id, mid) {
			return
		}
		raw := append([]byte(nil), m.Payload()...)
		go func() {
			defer h.releaseCommand(id)
			run, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			result, reason := 1, "invalid_command"
			if strictStop(raw) {
				if h.executeStop(run, id, token, number, cfg) == nil {
					result, reason = 0, ""
				} else {
					reason = "control_not_confirmed"
				}
			}
			if run.Err() != nil || !c.IsConnectionOpen() {
				return
			}
			t := c.Publish("devices/command/response/"+mid, 1, false, marshal(map[string]any{"result": result, "errcode": reason}))
			t.WaitTimeout(2 * time.Second)
		}()
	})
	ok = subscriptionGranted(t, filter)
	granted.Store(ok)
	return ok
}

func (h *handler) executeStop(ctx context.Context, id, token, number string, cfg map[string]any) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	local, ok := h.localStopScope(id, token)
	if !ok || !sameConfig(local, cfg) {
		return errors.New("binding changed")
	}
	platform := sdk.NewPlatformClient(h.info, &http.Client{Timeout: 3 * time.Second})
	check := func() error {
		local, ok := h.localStopScope(id, token)
		if !ok || !sameConfig(local, cfg) {
			return errors.New("binding changed")
		}
		raw, e := platform.ServiceAccessList(ctx)
		if e != nil || !findStopScope(raw, id, token, number, cfg) {
			return errors.New("binding authorization absent")
		}
		return nil
	}
	if e := check(); e != nil {
		return e
	}
	c, e := parseConfig(cfg)
	if e != nil {
		return e
	}
	if c.main.base.Scheme != "https" || c.main.user == "" || c.main.pass == "" {
		return errors.New("control requires HTTPS and explicit digest auth")
	}
	factory := controlClientFor
	if h.controlHTTPClient != nil {
		factory = h.controlHTTPClient
	}
	cl, e := factory(ctx, c.main, h.allow)
	if e != nil {
		return e
	}
	defer cl.CloseIdleConnections()
	return stopVendor(ctx, c.main, cl, value(cfg, "remote_id"), check)
}

// Pin one operator-allowed destination for the whole short control transaction.
func controlClientFor(ctx context.Context, c source, allow []*net.IPNet) (*http.Client, error) {
	ips, e := net.DefaultResolver.LookupIPAddr(ctx, c.base.Hostname())
	if e != nil || len(ips) != 1 || !permitted(ips[0].IP, allow) {
		return nil, errors.New("control endpoint requires one allowed destination")
	}
	ip := ips[0].IP.String()
	tr := &http.Transport{Proxy: nil, DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, e := net.SplitHostPort(address)
		if e != nil || !strings.EqualFold(host, c.base.Hostname()) {
			return nil, errors.New("control address changed")
		}
		d := net.Dialer{}
		return d.DialContext(ctx, network, net.JoinHostPort(ip, port))
	}}
	return &http.Client{Timeout: 3 * time.Second, Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, nil
}

type slot struct {
	Active *bool `json:"active"`
	Max    *int  `json:"max_current"`
}

func slot4(slots []slot) (bool, error) {
	if len(slots) < 5 || len(slots) > 64 || slots[4].Active == nil || slots[4].Max == nil || !*slots[4].Active {
		return false, errors.New("manual slot support not proven")
	}
	v := *slots[4].Max
	if v != 0 && (v < 6000 || v > 32000) {
		return false, errors.New("invalid manual slot state")
	}
	return v == 0, nil
}

func stopVendor(ctx context.Context, c source, cl *http.Client, remote string, check func() error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if c.base.Scheme != "https" || c.user == "" || c.pass == "" {
		return errors.New("authorized HTTPS required")
	}
	var id identity
	if e := getJSON(ctx, c, cl, "/info/name", &id); e != nil {
		return e
	}
	if id.UID == "" || len(id.UID) > 128 || strings.ContainsAny(id.UID, "\x00\r\n") {
		return errors.New("upstream identity invalid")
	}
	switch id.Type {
	case "warp", "warp1", "warp2", "warp3", "warp4":
	default:
		return errors.New("not documented charger")
	}
	sum := sha256.Sum256([]byte("warp:" + id.UID))
	if "warp-"+hex.EncodeToString(sum[:16]) != remote {
		return errors.New("upstream identity mismatch")
	}
	// Demand a device-authentication challenge on a non-mutating endpoint before
	// constructing the POST digest. Never send an anonymous mutation or retry it.
	u := *c.base
	u.Path = "/evse/slots"
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if e != nil {
		return e
	}
	r, e := cl.Do(req)
	if e != nil {
		return errors.New("slot auth probe failed")
	}
	ch := challenge(r.Header)
	status := r.StatusCode
	r.Body.Close()
	if status != http.StatusUnauthorized || ch == "" {
		return errors.New("authenticated slot endpoint required")
	}
	var slots []slot
	if e := getJSON(ctx, c, cl, "/evse/slots", &slots); e != nil {
		return e
	}
	already, e := slot4(slots)
	if e != nil {
		return e
	}
	if e = check(); e != nil {
		return e
	}
	if already {
		return nil
	} // fresh verified independent slot; no duplicate writes
	u.Path = "/evse/stop_charging"
	auth, e := authDigestMethod(ch, c.user, c.pass, u.RequestURI(), http.MethodPost)
	if e != nil {
		return e
	}
	req, e = http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader([]byte("null")))
	if e != nil {
		return e
	}
	req.Header.Set("Authorization", auth)
	req.Header.Set("Content-Type", "application/json")
	// Ensure Go transport cannot retry a write on reused connection.
	req.GetBody = nil
	r, e = cl.Do(req)
	if e != nil {
		return errors.New("stop request delivery uncertain")
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 4096))
	r.Body.Close()
	if r.StatusCode < 200 || r.StatusCode >= 300 {
		return errors.New("stop request rejected")
	}
	// Read back from the independent vendor GET, not the command response.
	for attempt := 0; attempt < 3; attempt++ {
		slots = nil
		if e = getJSON(ctx, c, cl, "/evse/slots", &slots); e != nil {
			return e
		}
		stopped, e := slot4(slots)
		if e != nil {
			return e
		}
		if stopped {
			return check()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
	return errors.New("manual stop slot not confirmed")
}
