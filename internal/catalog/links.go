package catalog

import (
	"encoding/base64"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

func FileType(format string) (ext, mime string) {
	switch format {
	case "full", "provider":
		return "yaml", "text/yaml"
	case "singbox":
		return "json", "application/json"
	case "links", "base64":
		return "txt", "text/plain"
	}
	return "", ""
}

func object(m map[string]any, k string) map[string]any {
	obj, _ := m[k].(map[string]any)
	return obj
}

// URI components use percent escapes, including '+' in a password or label.
func escapePart(s string) string { return strings.ReplaceAll(url.QueryEscape(s), "+", "%20") }

// shareLink receives a validated node. Never include real query parameters,
// userinfo, paths, or reversible encoded secrets in a masked representation.
func shareLink(n Node, redact bool) string {
	host := net.JoinHostPort(n.Server, strconv.Itoa(n.Port))
	prefix := n.Type + "://"
	if redact {
		return prefix + "••••@" + host + "#" + n.Name
	}
	m := n.Options
	q := url.Values{}
	set := func(k, v string) {
		if v != "" {
			q.Set(k, v)
		}
	}
	boolean := func(k, field string) {
		if value, ok := m[field].(bool); ok {
			if value {
				q.Set(k, "1")
			} else {
				q.Set(k, "0")
			}
		}
	}
	auth := ""
	if m["udp"] == false {
		q.Set("udp", "0")
	}
	if alpn, ok := m["alpn"].([]string); ok {
		set("alpn", strings.Join(alpn, ","))
	}
	pass := str(m, "password")
	switch n.Type {
	case "vmess":
		return vmessLink(n)
	case "trojan", "anytls":
		auth = escapePart(pass)
		set("sni", str(m, "sni"))
		set("fp", str(m, "client-fingerprint"))
		if n.Type == "anytls" {
			boolean("insecure", "skip-cert-verify")
		} else {
			q.Set("security", "tls")
			set("type", str(m, "network"))
		}
	case "vless":
		auth = escapePart(str(m, "uuid"))
		q.Set("encryption", "none")
		q.Set("type", str(m, "network"))
		q.Set("security", "none")
		if m["tls"] == true {
			q.Set("security", "tls")
		}
		if reality := object(m, "reality-opts"); reality != nil {
			q.Set("security", "reality")
			q.Set("pbk", str(reality, "public-key"))
			q.Set("sid", str(reality, "short-id"))
			set("spx", n.SpiderX)
		}
		set("sni", str(m, "servername"))
		set("fp", str(m, "client-fingerprint"))
		set("flow", str(m, "flow"))
		set("packetEncoding", str(m, "packet-encoding"))
	case "ss":
		method := str(m, "cipher")
		if strings.HasPrefix(method, "2022-") {
			auth = escapePart(method) + ":" + escapePart(pass)
		} else {
			auth = base64.RawURLEncoding.EncodeToString([]byte(method + ":" + pass))
		}
	case "socks5":
		if user := str(m, "username"); user != "" {
			auth = escapePart(user) + ":" + escapePart(pass)
		}
		boolean("tls", "tls")
		boolean("insecure", "skip-cert-verify")
	case "hysteria2":
		auth = escapePart(pass)
		for _, key := range []string{"sni", "obfs", "obfs-password", "up", "down"} {
			set(key, str(m, key))
		}
		boolean("insecure", "skip-cert-verify")
	case "tuic":
		auth = escapePart(str(m, "uuid")) + ":" + escapePart(pass)
		set("sni", str(m, "sni"))
		set("congestion_control", str(m, "congestion-controller"))
		set("udp_relay_mode", str(m, "udp-relay-mode"))
		boolean("disable_sni", "disable-sni")
		boolean("zero_rtt_handshake", "reduce-rtt")
		boolean("insecure", "skip-cert-verify")
	}
	if n.Type == "trojan" || n.Type == "vless" {
		ws := object(m, "ws-opts")
		set("path", str(ws, "path"))
		set("host", str(object(ws, "headers"), "Host"))
		set("serviceName", str(object(m, "grpc-opts"), "grpc-service-name"))
		boolean("allowInsecure", "skip-cert-verify")
	}
	if auth != "" {
		auth += "@"
	}
	query := ""
	if len(q) > 0 {
		query = "?" + strings.ReplaceAll(q.Encode(), "+", "%20")
	}
	return prefix + auth + host + query + "#" + escapePart(n.Name)
}

func buildLinks(nodes []Node, encoded, redact bool) (string, error) {
	lines := make([]string, 0, len(nodes))
	for _, n := range nodes {
		line := shareLink(n, redact)
		if len(line) > 16384 {
			return "", fmt.Errorf("节点「%s」生成的链接过长，请使用 YAML", n.Name)
		}
		lines = append(lines, line)
	}
	content := strings.Join(lines, "\n")
	if encoded && !redact {
		content = base64.StdEncoding.EncodeToString([]byte(content))
	}
	return content, nil
}
