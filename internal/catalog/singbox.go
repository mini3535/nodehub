package catalog

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// buildSingBox emits a stand-alone loopback client profile. Never import
// inbounds, API settings, paths, or DNS servers from an untrusted source.
func buildSingBox(nodes []Node, names []string, via map[string]string, redact bool) (string, error) {
	outbounds := []map[string]any{{"type": "selector", "tag": "节点选择", "outbounds": names, "default": names[0]}}
	for _, n := range nodes {
		out, err := singOutbound(n, redact)
		if err != nil {
			return "", fmt.Errorf("节点「%s」%w", n.Name, err)
		}
		if prior := via[n.Name]; prior != "" {
			out["detour"] = prior
		}
		outbounds = append(outbounds, out)
	}
	profile := map[string]any{
		"inbounds":  []map[string]any{{"type": "mixed", "listen": "127.0.0.1", "listen_port": 2080}},
		"outbounds": outbounds,
		"dns":       map[string]any{"servers": []map[string]any{{"type": "local", "tag": "system"}}},
		"route":     map[string]any{"final": "节点选择", "default_domain_resolver": "system"},
	}
	raw, err := json.MarshalIndent(profile, "", "  ")
	return string(raw) + "\n", err
}

func singOutbound(n Node, redact bool) (map[string]any, error) {
	m := n.Options
	out := map[string]any{"type": n.Type, "tag": n.Name, "server": n.Server, "server_port": n.Port}
	secret := func(v any) any {
		if redact {
			return "••••"
		}
		return v
	}
	for _, k := range []string{"username", "password", "uuid"} {
		if v, ok := m[k]; ok {
			out[k] = secret(v)
		}
	}
	if m["udp"] == false {
		if n.Type == "anytls" {
			return nil, errors.New("已关闭 UDP，当前 sing-box AnyTLS 模板无法保留该限制，请改用 Mihomo")
		}
		out["network"] = "tcp"
	}
	if m["tls"] == true || n.Type == "tuic" || n.Type == "hysteria2" || n.Type == "trojan" || n.Type == "anytls" {
		tls := map[string]any{"enabled": true}
		out["tls"] = tls
		for _, k := range []string{"sni", "servername"} {
			if m[k] != nil {
				tls["server_name"] = m[k]
			}
		}
		if m["alpn"] != nil {
			tls["alpn"] = m["alpn"]
		}
		if m["skip-cert-verify"] == true {
			tls["insecure"] = true
		}
		if m["disable-sni"] == true {
			tls["disable_sni"] = true
		}
		if fp := str(m, "client-fingerprint"); fp != "" {
			tls["utls"] = map[string]any{"enabled": true, "fingerprint": fp}
		}
		if r := object(m, "reality-opts"); r != nil {
			tls["reality"] = map[string]any{"enabled": true, "public_key": secret(r["public-key"]), "short_id": secret(str(r, "short-id"))}
		}
	}
	switch n.Type {
	case "ss":
		out["type"] = "shadowsocks"
		out["method"] = m["cipher"]
	case "socks5":
		if m["tls"] == true {
			return nil, errors.New("启用了 SOCKS5 TLS，无法用此 sing-box 模板安全表示，请改用 Mihomo")
		}
		out["type"] = "socks"
		out["version"] = "5"
	case "vmess", "vless", "trojan":
		if n.Type == "vmess" {
			out["security"] = m["cipher"]
			out["alter_id"] = m["alterId"]
		}
		if m["flow"] != nil {
			out["flow"] = m["flow"]
		}
		if m["packet-encoding"] != nil {
			out["packet_encoding"] = m["packet-encoding"]
		}
		switch m["network"] {
		case "ws":
			ws := object(m, "ws-opts")
			transport := map[string]any{"type": "ws"}
			if ws["path"] != nil {
				transport["path"] = secret(ws["path"])
			}
			if host := str(object(ws, "headers"), "Host"); host != "" {
				transport["headers"] = map[string]any{"Host": secret(host)}
			}
			out["transport"] = transport
		case "grpc":
			out["transport"] = map[string]any{"type": "grpc", "service_name": secret(str(object(m, "grpc-opts"), "grpc-service-name"))}
		}
	case "tuic":
		for src, dst := range map[string]string{"congestion-controller": "congestion_control", "udp-relay-mode": "udp_relay_mode", "reduce-rtt": "zero_rtt_handshake"} {
			if m[src] != nil {
				out[dst] = m[src]
			}
		}
	case "hysteria2":
		if m["obfs"] != nil {
			out["obfs"] = map[string]any{"type": m["obfs"], "password": secret(m["obfs-password"])}
		}
		for _, k := range []string{"up", "down"} {
			if v := str(m, k); v != "" {
				mbps, err := strconv.ParseUint(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(v), "Mbps")), 10, 31)
				if err != nil || mbps == 0 {
					return nil, errors.New("的 sing-box 限速需为正整数 Mbps，例如 50 Mbps")
				}
				out[k+"_mbps"] = mbps
			}
		}
	}
	return out, nil
}
