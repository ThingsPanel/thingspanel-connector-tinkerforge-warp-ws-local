package main

import (
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var paramRE = regexp.MustCompile(`(?i)([a-z][a-z0-9_-]*)\s*=\s*(?:"((?:[^"\\]|\\.)*)"|([^,\s]+))`)

func authDigest(challenge, user, pass, uri string) (string, error) {
	return authDigestMethod(challenge, user, pass, uri, "GET")
}
func authDigestMethod(challenge, user, pass, uri, method string) (string, error) {
	fail := errors.New("unsupported or invalid digest challenge")
	if user == "" || !strings.HasPrefix(strings.ToLower(challenge), "digest ") {
		return "", fail
	}
	p := map[string]string{}
	for _, m := range paramRE.FindAllStringSubmatch(challenge[7:], -1) {
		k := strings.ToLower(m[1])
		if _, ok := p[k]; ok {
			return "", fail
		}
		v := m[2]
		if v == "" {
			v = m[3]
		}
		if strings.ContainsAny(v, "\r\n\\") {
			return "", fail
		}
		p[k] = v
	}
	if p["realm"] == "" || p["nonce"] == "" || len(p["nonce"]) > 512 || strings.ContainsAny(user, "\r\n") {
		return "", fail
	}
	algorithm := strings.ToUpper(p["algorithm"])
	if algorithm == "" {
		algorithm = "MD5"
	}
	hash := func(s string) string {
		if algorithm == "SHA-256" {
			a := sha256.Sum256([]byte(s))
			return hex.EncodeToString(a[:])
		}
		a := md5.Sum([]byte(s))
		return hex.EncodeToString(a[:])
	}
	if algorithm != "MD5" && algorithm != "SHA-256" {
		return "", fail
	}
	var useQOP bool
	if q := p["qop"]; q != "" {
		for _, v := range strings.Split(q, ",") {
			if strings.TrimSpace(v) == "auth" {
				useQOP = true
			}
		}
		if !useQOP {
			return "", fail
		}
	}
	ha1 := hash(user + ":" + p["realm"] + ":" + pass)
	ha2 := hash(method + ":" + uri)
	response := hash(ha1 + ":" + p["nonce"] + ":" + ha2)
	extra := ""
	if useQOP {
		b := make([]byte, 16)
		if _, e := rand.Read(b); e != nil {
			return "", fail
		}
		cnonce := hex.EncodeToString(b)
		response = hash(ha1 + ":" + p["nonce"] + ":00000001:" + cnonce + ":auth:" + ha2)
		extra = fmt.Sprintf(", qop=auth, nc=00000001, cnonce=%q", cnonce)
	}
	if p["opaque"] != "" {
		extra += fmt.Sprintf(", opaque=%q", p["opaque"])
	}
	return fmt.Sprintf("Digest username=%q, realm=%q, nonce=%q, uri=%q, response=%q, algorithm=%s%s", user, p["realm"], p["nonce"], uri, response, algorithm, extra), nil
}
