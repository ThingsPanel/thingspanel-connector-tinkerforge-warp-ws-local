package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
)

func numeric(m map[string]any, k string, def, min, max int) (int, error) {
	raw, ok := m[k]
	if !ok || raw == nil || raw == "" {
		return def, nil
	}
	var n int
	switch x := raw.(type) {
	case float64:
		n = int(x)
		if float64(n) != x {
			return 0, fmt.Errorf("%s must be integer", k)
		}
	case int:
		n = x
	case string:
		var err error
		n, err = strconv.Atoi(x)
		if err != nil {
			return 0, fmt.Errorf("%s must be integer", k)
		}
	default:
		return 0, fmt.Errorf("%s must be integer", k)
	}
	if n < min || n > max {
		return 0, fmt.Errorf("%s outside range", k)
	}
	return n, nil
}
func parseCIDRs(raw string, managed bool) ([]*net.IPNet, error) {
	if strings.TrimSpace(raw) == "" {
		if managed {
			return nil, errors.New("WARP_ALLOWED_CIDRS required in managed mode")
		}
		raw = "127.0.0.0/8,::1/128"
	}
	var out []*net.IPNet
	for _, item := range strings.Split(raw, ",") {
		_, n, e := net.ParseCIDR(strings.TrimSpace(item))
		if e != nil {
			return nil, errors.New("invalid WARP_ALLOWED_CIDRS")
		}
		ones, _ := n.Mask.Size()
		if ones == 0 {
			return nil, errors.New("allowlist /0 forbidden")
		}
		out = append(out, n)
	}
	return out, nil
}
func permitted(ip net.IP, allow []*net.IPNet) bool {
	if ip == nil || ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() {
		return false
	}
	for _, n := range allow {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}
func dialAllowed(ctx context.Context, network, address string, allow []*net.IPNet) (net.Conn, error) {
	host, port, e := net.SplitHostPort(address)
	if e != nil {
		return nil, errors.New("invalid upstream address")
	}
	ips, e := net.DefaultResolver.LookupIPAddr(ctx, host)
	if e != nil || len(ips) == 0 {
		return nil, errors.New("upstream DNS failed")
	}
	// Reject mixed DNS response rather than choosing a possibly unsafe endpoint.
	for _, ip := range ips {
		if !permitted(ip.IP, allow) {
			return nil, errors.New("upstream address outside operator allowlist")
		}
	}
	d := net.Dialer{}
	var last error
	for _, ip := range ips {
		conn, e := d.DialContext(ctx, network, net.JoinHostPort(ip.IP.String(), port))
		if e == nil {
			return conn, nil
		}
		last = e
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	_ = last
	return nil, errors.New("upstream connection failed")
}
