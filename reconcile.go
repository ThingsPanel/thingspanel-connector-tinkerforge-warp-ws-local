package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"strings"
	"time"

	sdk "github.com/thingspanel/device-connector-sdk-go"
)

func startReconciliation(ctx context.Context, platform *sdk.PlatformClient, h *handler) {
	if h.info.BackendURL == "" {
		slog.Warn("binding reconciliation disabled: THINGSPANEL_BACKEND_URL is empty")
		return
	}
	interval := 60 * time.Second
	if raw := strings.TrimSpace(getenv("SERVICE_SYNC_INTERVAL")); raw != "" {
		if d, e := time.ParseDuration(raw); e == nil && d >= 5*time.Second {
			interval = d
		}
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if err := reconcileOnce(ctx, platform, h); err != nil {
			if sdk.IsAuthFailure(err) {
				slog.Error("reconciliation stopped: managed runtime identity rejected")
				h.clearBindings()
				return
			}
			slog.Warn("binding reconciliation failed")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-h.reconcile:
		}
	}
}

func reconcileOnce(ctx context.Context, platform *sdk.PlatformClient, h *handler) error {
	raw, err := platform.ServiceAccessList(ctx)
	if err != nil {
		return err
	}
	var accesses []map[string]any
	if len(raw) > 0 && string(raw) != "null" {
		if err = json.Unmarshal(raw, &accesses); err != nil {
			return err
		}
	}
	authority := strictJSON(raw)
	counts := bindingCounts(accesses)
	seen := map[string]bool{}
	current, tokens := h.snapshot()
	for _, access := range accesses {
		voucher := parseMap(access["voucher"])
		devices, _ := access["devices"].([]any)
		for _, item := range devices {
			dev, ok := item.(map[string]any)
			if !ok {
				continue
			}
			id, _ := dev["id"].(string)
			if id == "" {
				continue
			}
			cfg := managedStopConfig(access, voucher, dev)
			if !authority || !counts.unique(access, dev) {
				cfg = callbackMonitorConfig(cfg)
			}
			deviceVoucher := parseMap(dev["voucher"])
			token, _ := deviceVoucher["username"].(string)
			if old, ok := current[id]; !ok || tokens[id] != token {
				err = h.replace(id, token, cfg)
			} else if !sameConfig(old, cfg) {
				err = h.replace(id, token, cfg)
			} else {
				err = nil
			}
			if err != nil {
				slog.Warn("could not apply binding")
				continue
			}
			seen[id] = true
		}
	}
	for id := range current {
		if !seen[id] {
			_ = h.OnDeviceDelete(ctx, sdk.DeviceDeleteRequest{DeviceID: id})
		}
	}
	return nil
}

func parseMap(v any) map[string]any {
	out := map[string]any{}
	switch x := v.(type) {
	case string:
		_ = json.Unmarshal([]byte(x), &out)
	case map[string]any:
		for k, v := range x {
			out[k] = v
		}
	}
	return out
}
func sameConfig(a, b map[string]any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}
func getenv(k string) string { return strings.TrimSpace(os.Getenv(k)) }

// Both authoritative reconciliation and the fresh pre-write scope check must
// derive the same config. Tenant access voucher is not a per-device stop grant.
func managedStopConfig(access, voucher, dev map[string]any) map[string]any {
	cfg := clone(voucher)
	if cfg == nil {
		cfg = map[string]any{}
	}
	cfg = callbackMonitorConfig(cfg)
	delete(cfg, "device_number")
	delete(cfg, "platform_device_number")
	protocol := parseMap(dev["protocol_config"])
	cfg["remote_id"] = protocol["remote_id"]
	if n := value(protocol, "device_number"); n != "" {
		cfg["device_number"] = n
	}
	if n := value(dev, "device_number"); n != "" {
		cfg["platform_device_number"] = n
	}
	if strictProtocol, ok := strictObject(dev["protocol_config"]); ok && strictProtocol["enable_stop_control"] == true {
		if scope, ok := nativeStopBinding(access, dev, strictProtocol); ok {
			cfg["enable_stop_control"] = true
			cfg["managed_stop_scope"] = scope
		}
	}
	return cfg
}

// Validate every nested JSON key before authority is derived. The stock API's
// vouchers and protocol_config are serialized JSON strings; untyped object
// alternatives and ambiguous duplicate (including case aliases) are denied.
func strictJSON(raw []byte) bool {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var visit func(int) bool
	visit = func(depth int) bool {
		if depth > 64 {
			return false
		}
		tok, err := d.Token()
		if err != nil {
			return false
		}
		switch tok {
		case json.Delim('{'):
			seen := map[string]bool{}
			for d.More() {
				k, err := d.Token()
				key, ok := k.(string)
				key = strings.ToLower(key)
				if err != nil || !ok || seen[key] {
					return false
				}
				seen[key] = true
				if !visit(depth + 1) {
					return false
				}
			}
			t, e := d.Token()
			return e == nil && t == json.Delim('}')
		case json.Delim('['):
			for d.More() {
				if !visit(depth + 1) {
					return false
				}
			}
			t, e := d.Token()
			return e == nil && t == json.Delim(']')
		default:
			_, isDelim := tok.(json.Delim)
			return !isDelim
		}
	}
	if !visit(0) {
		return false
	}
	_, err := d.Token()
	return err == io.EOF
}

func strictObject(v any) (map[string]any, bool) {
	s, ok := v.(string)
	if !ok || !strictJSON([]byte(s)) {
		return nil, false
	}
	var obj map[string]any
	if json.Unmarshal([]byte(s), &obj) != nil || obj == nil {
		return nil, false
	}
	return obj, true
}

type scopeCounts struct{ access, device, number map[string]int }

func bindingCounts(accesses []map[string]any) scopeCounts {
	c := scopeCounts{map[string]int{}, map[string]int{}, map[string]int{}}
	for _, a := range accesses {
		c.access[rawSecret(a, "id")]++
		ds, _ := a["devices"].([]any)
		for _, item := range ds {
			if dev, ok := item.(map[string]any); ok {
				c.device[rawSecret(dev, "id")]++
				c.number[rawSecret(dev, "device_number")]++
			}
		}
	}
	return c
}
func (c scopeCounts) unique(a, dev map[string]any) bool {
	return c.access[rawSecret(a, "id")] == 1 && c.device[rawSecret(dev, "id")] == 1 && c.number[rawSecret(dev, "device_number")] == 1
}
