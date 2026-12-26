package catalog

import (
	"errors"
	"fmt"
	"slices"
	"strconv"

	"go.yaml.in/yaml/v3"
)

// Only extract named client outbounds. Groups may refer to thousands of
// entries and are never decoded, expanded, or executed during import.
func ignoreSingGroup(v *yaml.Node) bool {
	if v.Kind != yaml.MappingNode {
		return false
	}
	typ := ""
	for i := 0; i+1 < len(v.Content); i += 2 {
		if v.Content[i].Value == "type" {
			if typ != "" {
				return false
			}
			typ = v.Content[i+1].Value
		}
	}
	return slices.Contains([]string{"selector", "urltest", "direct", "block", "dns"}, typ)
}

func copyFields(dst, src map[string]any, fields map[string]string) {
	for key, name := range fields {
		if v, ok := src[key]; ok {
			dst[name] = v
		}
	}
}
func fromSingOutbound(v map[string]any) (Node, error) {
	m := map[string]any{}
	n := Node{Name: str(v, "tag"), Type: str(v, "type"), Server: str(v, "server"), Source: "singbox", Options: m}
	n.Port, _ = strconv.Atoi(fmt.Sprint(v["server_port"]))
	if n.Name == "" {
		n.Name = n.Server + " · " + strconv.Itoa(n.Port)
	}
	keys := "type tag server server_port network "
	switch n.Type {
	case "vless":
		keys += "uuid flow packet_encoding transport tls"
		copyFields(m, v, map[string]string{"flow": "flow", "packet_encoding": "packet-encoding"})
	case "vmess":
		keys += "uuid security alter_id transport tls"
		copyFields(m, v, map[string]string{"security": "cipher", "alter_id": "alterId"})
	case "trojan":
		keys += "password transport tls"
	case "anytls":
		keys += "password tls"
	case "shadowsocks":
		n.Type = "ss"
		keys += "method password"
		m["cipher"] = v["method"]
	case "socks":
		n.Type = "socks5"
		keys += "version username password"
		if version, ok := v["version"]; ok && fmt.Sprint(version) != "5" {
			return n, errors.New("仅支持 SOCKS5")
		}
	case "tuic":
		keys += "uuid password congestion_control udp_relay_mode zero_rtt_handshake tls"
		copyFields(m, v, map[string]string{"congestion_control": "congestion-controller", "udp_relay_mode": "udp-relay-mode", "zero_rtt_handshake": "reduce-rtt"})
	case "hysteria2":
		keys += "password obfs up_mbps down_mbps tls"
		if raw, ok := v["obfs"]; ok {
			opts, ok := raw.(map[string]any)
			if !ok || validateKeys(opts, "type password") != nil || str(opts, "type") != "salamander" {
				return n, errors.New("仅支持 Salamander 混淆")
			}
			copyFields(m, opts, map[string]string{"type": "obfs", "password": "obfs-password"})
		}
		for _, key := range []string{"up", "down"} {
			if rate, ok := v[key+"_mbps"]; ok {
				a, e := strconv.ParseUint(fmt.Sprint(rate), 10, 31)
				if e != nil || a == 0 {
					return n, errors.New("速率应为正整数 Mbps")
				}
				m[key] = fmt.Sprintf("%d Mbps", a)
			}
		}
	default:
		return n, errors.New("暂不支持此 sing-box 出站类型")
	}
	if err := validateKeys(v, keys); err != nil {
		return n, err
	}
	copyFields(m, v, map[string]string{"uuid": "uuid", "username": "username", "password": "password"})
	if net, ok := v["network"]; ok {
		if net != "tcp" {
			return n, errors.New("仅支持默认网络或仅 TCP 的出站")
		}
		m["udp"] = false
	}
	if err := importSingTLS(n, v); err != nil {
		return n, err
	}
	if raw, exists := v["transport"]; exists {
		tr, ok := raw.(map[string]any)
		if !ok {
			return n, errors.New("transport 必须是对象")
		}
		switch str(tr, "type") {
		case "ws":
			if e := validateKeys(tr, "type path headers"); e != nil {
				return n, e
			}
			m["network"] = "ws"
			opts := map[string]any{}
			copyFields(opts, tr, map[string]string{"path": "path", "headers": "headers"})
			if headers := object(opts, "headers"); headers != nil {
				if hosts, ok := headers["Host"].([]any); ok && len(hosts) == 1 {
					headers["Host"] = hosts[0]
				}
			}
			if len(opts) != 0 {
				m["ws-opts"] = opts
			}
		case "grpc":
			if e := validateKeys(tr, "type service_name"); e != nil {
				return n, e
			}
			m["network"] = "grpc"
			if name, ok := tr["service_name"]; ok && name != "" {
				m["grpc-opts"] = map[string]any{"grpc-service-name": name}
			}
		default:
			return n, errors.New("仅支持默认 TCP 或 WS、gRPC 传输")
		}
	}
	err := n.Validate()
	return n, err
}
func importSingTLS(n Node, v map[string]any) error {
	raw, exists := v["tls"]
	tls, ok := raw.(map[string]any)
	mandatory := slices.Contains([]string{"trojan", "anytls", "tuic", "hysteria2"}, n.Type)
	if !exists && !mandatory {
		return nil
	}
	if !ok {
		return errors.New("请检查此出站的 TLS 设置")
	}
	if tls["enabled"] != true {
		if !mandatory && len(tls) == 1 && tls["enabled"] == false {
			return nil
		}
		return errors.New("此出站需要明确启用 TLS")
	}
	if err := validateKeys(tls, "enabled server_name alpn insecure utls reality disable_sni"); err != nil {
		return err
	}
	m := n.Options
	sni := "sni"
	if !mandatory {
		m["tls"] = true
		sni = "servername"
	}
	copyFields(m, tls, map[string]string{"server_name": sni, "alpn": "alpn", "insecure": "skip-cert-verify", "disable_sni": "disable-sni"})
	if raw, exists := tls["utls"]; exists {
		fp, ok := raw.(map[string]any)
		if !ok || fp["enabled"] != true || str(fp, "fingerprint") == "" || validateKeys(fp, "enabled fingerprint") != nil {
			return errors.New("请检查 uTLS 客户端指纹")
		}
		m["client-fingerprint"] = fp["fingerprint"]
	}
	if raw, exists := tls["reality"]; exists {
		opts, ok := raw.(map[string]any)
		if !ok || n.Type != "vless" || opts["enabled"] != true || validateKeys(opts, "enabled public_key short_id") != nil {
			return errors.New("请检查 VLESS REALITY 选项")
		}
		params := map[string]any{}
		copyFields(params, opts, map[string]string{"public_key": "public-key", "short_id": "short-id"})
		m["reality-opts"] = params
	}
	return nil
}
