package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

const maxFrame = 256 * 1024

type sample struct {
	remoteID, name string
	values         map[string]any
	observed       time.Time
}
type identity struct {
	UID         string `json:"uid"`
	Name        string `json:"name"`
	Type        string `json:"type"`
	DisplayType string `json:"display_type"`
}
type event struct {
	Topic   string          `json:"topic"`
	Payload json.RawMessage `json:"payload"`
}

func challenge(h http.Header) string {
	for _, v := range h.Values("WWW-Authenticate") {
		if strings.HasPrefix(strings.ToLower(v), "digest ") {
			return v
		}
	}
	return ""
}
func clientFor(c source, a []*net.IPNet, timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, Transport: &http.Transport{Proxy: nil, DialContext: func(ctx context.Context, n, b string) (net.Conn, error) { return dialAllowed(ctx, n, b, a) }}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}
func getJSON(ctx context.Context, c source, cl *http.Client, path string, out any) error {
	u := *c.base
	u.Path = path
	auth := ""
	for attempt := 0; attempt < 2; attempt++ {
		req, e := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
		if e != nil {
			return errors.New("invalid source request")
		}
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		r, e := cl.Do(req)
		if e != nil {
			return errors.New("source GET unavailable")
		}
		if r.StatusCode == 401 && attempt == 0 {
			ch := challenge(r.Header)
			r.Body.Close()
			auth, e = authDigest(ch, c.user, c.pass, u.RequestURI())
			if e != nil {
				return e
			}
			continue
		}
		if r.StatusCode != 200 {
			r.Body.Close()
			return errors.New("source GET rejected")
		}
		b, e := io.ReadAll(io.LimitReader(r.Body, maxFrame+1))
		r.Body.Close()
		if e != nil || len(b) > maxFrame || json.Unmarshal(b, out) != nil {
			return errors.New("invalid source GET response")
		}
		return nil
	}
	return errors.New("source authentication rejected")
}
func dialWS(ctx context.Context, c source, a []*net.IPNet, timeout time.Duration) (*websocket.Conn, error) {
	u := *c.base
	u.Path = "/ws"
	if u.Scheme == "https" {
		u.Scheme = "wss"
	} else {
		u.Scheme = "ws"
	}
	d := websocket.Dialer{HandshakeTimeout: timeout, NetDialContext: func(ctx context.Context, n, b string) (net.Conn, error) { return dialAllowed(ctx, n, b, a) }}
	h := http.Header{}
	for i := 0; i < 2; i++ {
		ws, r, e := d.DialContext(ctx, u.String(), h)
		if e == nil {
			ws.SetReadLimit(maxFrame)
			return ws, nil
		}
		if r != nil && r.StatusCode == 401 && i == 0 {
			ch := challenge(r.Header)
			if r.Body != nil {
				r.Body.Close()
			}
			v, e := authDigest(ch, c.user, c.pass, u.RequestURI())
			if e != nil {
				return nil, e
			}
			h.Set("Authorization", v)
			continue
		}
		if r != nil && r.Body != nil {
			r.Body.Close()
		}
		return nil, errors.New("WebSocket handshake rejected or unavailable")
	}
	return nil, errors.New("WebSocket authentication rejected")
}

type decoder struct {
	features                     map[string]bool
	meterIndex                   int
	pmOnly, dropPM               bool
	values                       map[string]any
	ids                          []int
	stateSeen, meterSeen, pmSeen bool
}

func number(raw json.RawMessage) (float64, bool) {
	var p *float64
	if json.Unmarshal(raw, &p) != nil || p == nil || math.IsNaN(*p) || math.IsInf(*p, 0) {
		return 0, false
	}
	return *p, true
}
func fieldMap(raw json.RawMessage) (map[string]json.RawMessage, error) {
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil || m == nil {
		return nil, errors.New("invalid object payload")
	}
	return m, nil
}
func (d *decoder) storeNum(m map[string]json.RawMessage, source, dest string, scale float64) {
	if n, ok := number(m[source]); ok && math.Abs(n*scale) < 1e15 {
		d.values[dest] = n * scale
	} else {
		delete(d.values, dest)
	}
}
func (d *decoder) process(e event) error {
	if d.pmOnly && !strings.HasPrefix(e.Topic, "power_manager/") {
		return nil
	}
	if d.dropPM && strings.HasPrefix(e.Topic, "power_manager/") {
		return nil
	}
	switch e.Topic {
	case "evse/state":
		m, err := fieldMap(e.Payload)
		if err != nil {
			return err
		}
		n, ok := number(m["iec61851_state"])
		if !ok || n != math.Trunc(n) || n < 0 || n > 255 {
			return errors.New("invalid CP state")
		}
		d.values["iec61851_state_raw"] = n
		d.stateSeen = true
	case "evse/external_current", "evse/user_current":
		m, err := fieldMap(e.Payload)
		if err != nil {
			return err
		}
		dest := "configured_external_current_a"
		if e.Topic == "evse/user_current" {
			dest = "configured_user_current_a"
		}
		d.storeNum(m, "current", dest, .001)
	case "evse/user_enabled":
		m, err := fieldMap(e.Payload)
		if err != nil {
			return err
		}
		var b *bool
		if json.Unmarshal(m["enabled"], &b) == nil && b != nil {
			d.values["user_enabled"] = *b
		}
	case "ev/state":
		if !d.features["iso15118"] {
			return nil
		}
		m, err := fieldMap(e.Payload)
		if err != nil {
			return err
		}
		n, ok := number(m["soc"])
		if ok && n >= 0 && n <= 100 {
			d.values["vehicle_soc_pct"] = n
		} else {
			delete(d.values, "vehicle_soc_pct")
		}
	case "meter/values":
		if !d.features["meter"] || d.features["meters"] {
			return nil
		}
		m, err := fieldMap(e.Payload)
		if err != nil {
			return err
		}
		d.storeNum(m, "power", "active_power_w", 1)
		d.storeNum(m, "energy_abs", "import_energy_kwh", 1)
		d.storeNum(m, "energy_rel", "relative_energy_kwh", 1)
		_, p := d.values["active_power_w"]
		_, en := d.values["import_energy_kwh"]
		d.meterSeen = p || en
	case "meter/all_values":
		if !d.features["meter_all_values"] || d.features["meters"] {
			return nil
		}
		var a []json.RawMessage
		if json.Unmarshal(e.Payload, &a) != nil || len(a) < 6 {
			return errors.New("invalid legacy phase array")
		}
		for i := 0; i < 3; i++ {
			for j, k := range []string{"voltage_l%d_v", "current_l%d_a"} {
				dest := fmt.Sprintf(k, i+1)
				if n, ok := number(a[i+3*j]); ok {
					d.values[dest] = n
				} else {
					delete(d.values, dest)
				}
			}
		}
	case fmt.Sprintf("meters/%d/value_ids", d.meterIndex):
		if !d.features["meters"] {
			return nil
		}
		var ids []int
		if json.Unmarshal(e.Payload, &ids) != nil || len(ids) == 0 || len(ids) > 512 {
			return errors.New("invalid meter IDs")
		}
		seen := map[int]bool{}
		for _, id := range ids {
			if id < 0 || seen[id] {
				return errors.New("duplicate or invalid meter ID")
			}
			seen[id] = true
		}
		d.ids = ids
		for _, key := range meterKeys {
			delete(d.values, key)
		}
		d.meterSeen = false
	case fmt.Sprintf("meters/%d/values", d.meterIndex):
		if !d.features["meters"] {
			return nil
		}
		if len(d.ids) == 0 {
			return nil
		}
		var a []json.RawMessage
		if json.Unmarshal(e.Payload, &a) != nil || len(a) != len(d.ids) {
			return errors.New("meter ID/value length mismatch")
		}
		for _, key := range meterKeys {
			delete(d.values, key)
		}
		d.meterSeen = false
		for i, id := range d.ids {
			if key, ok := meterKeys[id]; ok {
				if v, ok := number(a[i]); ok {
					d.values[key] = v
					d.meterSeen = true
				}
			}
		}
	case "power_manager/state":
		m, err := fieldMap(e.Payload)
		if err != nil {
			return err
		}
		d.storeNum(m, "external_control", "pm_external_control_raw", 1)
	case "power_manager/low_level_state":
		m, err := fieldMap(e.Payload)
		if err != nil {
			return err
		}
		var b *bool
		if json.Unmarshal(m["is_3phase"], &b) != nil || b == nil {
			return errors.New("invalid power manager phase state")
		}
		n := 1
		if *b {
			n = 3
		}
		d.values["pm_active_phases"] = n
		d.pmSeen = true
	}
	return nil
}

var meterKeys = map[int]string{74: "active_power_w", 209: "import_energy_kwh", 13: "current_l1_a", 17: "current_l2_a", 21: "current_l3_a", 1: "voltage_l1_v", 2: "voltage_l2_v", 3: "voltage_l3_v"}

func (d *decoder) ready() bool {
	if d.pmOnly {
		return d.pmSeen
	}
	return d.stateSeen && (!(d.features["meter"] || d.features["meters"]) || d.meterSeen)
}
func readSnapshot(ctx context.Context, c source, a []*net.IPNet, timeout time.Duration, d *decoder) error {
	ws, e := dialWS(ctx, c, a, timeout)
	if e != nil {
		return e
	}
	defer ws.Close()
	stop := context.AfterFunc(ctx, func() { ws.Close() })
	defer stop()
	deadline, _ := ctx.Deadline()
	ws.SetReadDeadline(deadline)
	settled := false
	for messages := 0; messages < 1024; messages++ {
		if d.ready() && !settled {
			settled = true
			wait := time.Now().Add(350 * time.Millisecond)
			if wait.Before(deadline) {
				ws.SetReadDeadline(wait)
			}
		}
		kind, b, e := ws.ReadMessage()
		if e != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if d.ready() {
				if n, ok := e.(net.Error); ok && n.Timeout() {
					return nil
				}
				if websocket.IsCloseError(e, websocket.CloseNormalClosure) {
					return nil
				}
			}
			return errors.New("incomplete or disconnected WARP snapshot")
		}
		if kind != websocket.TextMessage {
			continue
		}
		dec := json.NewDecoder(bytes.NewReader(b))
		for frames := 0; frames < 1024; frames++ {
			var evt event
			e := dec.Decode(&evt)
			if e == io.EOF {
				break
			}
			if e != nil || evt.Topic == "" || len(evt.Topic) > 128 {
				return errors.New("invalid WARP event")
			}
			if e = d.process(evt); e != nil {
				return e
			}
			if frames == 1023 {
				return errors.New("event limit exceeded")
			}
		}
	}
	return errors.New("snapshot event limit exceeded")
}
func collect(ctx context.Context, c endpointConfig, a []*net.IPNet) (sample, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	cl := clientFor(c.main, a, c.timeout)
	defer cl.CloseIdleConnections()
	var id identity
	var feats []string
	if e := getJSON(ctx, c.main, cl, "/info/name", &id); e != nil {
		return sample{}, e
	}
	if id.UID == "" || len(id.UID) > 128 || strings.ContainsAny(id.UID, "\r\n\x00") || len(id.Name) > 128 {
		return sample{}, errors.New("missing or invalid WARP stable UID")
	}
	switch id.Type {
	case "warp", "warp1", "warp2", "warp3", "warp4":
	default:
		return sample{}, errors.New("unsupported WARP model type")
	}
	if e := getJSON(ctx, c.main, cl, "/info/features", &feats); e != nil {
		return sample{}, e
	}
	if len(feats) > 256 {
		return sample{}, errors.New("invalid features")
	}
	f := map[string]bool{}
	for _, k := range feats {
		f[k] = true
	}
	d := decoder{features: f, meterIndex: c.meter, dropPM: c.pm != nil, values: map[string]any{}}
	if e := readSnapshot(ctx, c.main, a, c.timeout, &d); e != nil {
		return sample{}, e
	}
	if c.pm != nil {
		pmClient := clientFor(*c.pm, a, c.timeout)
		defer pmClient.CloseIdleConnections()
		var pmID identity
		if e := getJSON(ctx, *c.pm, pmClient, "/info/name", &pmID); e != nil {
			return sample{}, e
		}
		if pmID.Type != "wem" || pmID.UID == "" || pmID.UID == id.UID {
			return sample{}, errors.New("invalid distinct WARP Energy Manager identity")
		}
		pm := decoder{pmOnly: true, values: map[string]any{}}
		if e := readSnapshot(ctx, *c.pm, a, c.timeout, &pm); e != nil {
			return sample{}, e
		}
		for k, v := range pm.values {
			d.values[k] = v
		}
	}
	sum := sha256.Sum256([]byte("warp:" + id.UID))
	name := id.Name
	if name == "" {
		name = id.DisplayType
	}
	if name == "" {
		name = "Tinkerforge WARP"
	}
	d.values["warp_type"] = id.Type
	return sample{remoteID: "warp-" + hex.EncodeToString(sum[:16]), name: name, values: d.values, observed: time.Now().UTC()}, nil
}
