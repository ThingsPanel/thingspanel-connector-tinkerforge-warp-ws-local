package main

import (
	"errors"
	"net/url"
	"strings"
	"time"
)

type source struct {
	base       *url.URL
	user, pass string
}
type endpointConfig struct {
	main              source
	pm                *source
	meter             int
	timeout, interval time.Duration
}

func sourceConfig(raw, user, pass string) (source, error) {
	out := source{}
	u, e := url.Parse(strings.TrimSpace(raw))
	if e != nil || u == nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return out, errors.New("endpoint requires HTTP(S) origin without credentials/path/query")
	}
	if strings.ContainsAny(user+pass, "\r\n\x00") || len(user) > 256 || len(pass) > 1024 || (user == "") != (pass == "") {
		return out, errors.New("invalid separate digest credentials")
	}
	u.Path = ""
	return source{u, user, pass}, nil
}
func rawSecret(v map[string]any, k string) string { x, _ := v[k].(string); return x }
func parseConfig(v map[string]any) (endpointConfig, error) {
	c := endpointConfig{}
	for _, k := range []string{"endpoint", "username", "password", "energy_manager_endpoint", "energy_manager_username", "energy_manager_password"} {
		if raw, ok := v[k]; ok && raw != nil {
			if _, ok := raw.(string); !ok {
				return c, errors.New("invalid source configuration field type")
			}
		}
	}
	var e error
	c.main, e = sourceConfig(value(v, "endpoint"), rawSecret(v, "username"), rawSecret(v, "password"))
	if e != nil {
		return c, e
	}
	if raw := value(v, "energy_manager_endpoint"); raw != "" {
		p, e := sourceConfig(raw, rawSecret(v, "energy_manager_username"), rawSecret(v, "energy_manager_password"))
		if e != nil {
			return c, e
		}
		if p.base.String() == c.main.base.String() {
			return c, errors.New("separate energy manager endpoint must differ")
		}
		c.pm = &p
	} else if value(v, "energy_manager_username")+value(v, "energy_manager_password") != "" {
		return c, errors.New("energy manager credentials require distinct endpoint")
	}
	c.meter, e = numeric(v, "meter_index", 0, 0, 31)
	if e != nil {
		return c, e
	}
	t, e := numeric(v, "timeout_seconds", 10, 2, 30)
	if e != nil {
		return c, e
	}
	i, e := numeric(v, "interval_seconds", 15, 5, 3600)
	if e != nil {
		return c, e
	}
	c.timeout = time.Duration(t) * time.Second
	c.interval = time.Duration(i) * time.Second
	return c, nil
}
