// Package catalog handles local proxy configuration. It never contacts the
// endpoints, providers or URLs supplied in a configuration.
package catalog

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const MaxNodes = 3000

type Node struct {
	ID       string         `json:"id"`
	Name     string         `json:"name"`
	Type     string         `json:"type"`
	Server   string         `json:"server"`
	Port     int            `json:"port"`
	Options  map[string]any `json:"options,omitempty"`
	Tags     []string       `json:"tags"`
	Groups   []string       `json:"groups"`
	ServerID string         `json:"serverId"`
	Source   string         `json:"source"`
	// SpiderX belongs to a REALITY sharing URI and is excluded from Mihomo YAML.
	SpiderX  string `json:"spiderX,omitempty"`
	Disabled bool   `json:"disabled"`
}

type Group struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type Server struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Host string `json:"host"`
	Note string `json:"note"`
}

func ID() string { return rand.Text()[:20] }
func Hash(v any) string {
	b, _ := json.Marshal(v)
	d := sha256.Sum256(b)
	return hex.EncodeToString(d[:])
}
func (n Node) Fingerprint() string {
	return Hash([]any{n.Type, n.Server, n.Port, n.Options, n.SpiderX})
}
func (n Node) Proxy(hide bool) map[string]any {
	out := map[string]any{"name": n.Name, "type": n.Type, "server": n.Server, "port": n.Port}
	for k, v := range n.Options {
		if hide && (k == "ws-opts" || k == "grpc-opts") {
			out[k] = "••••"
			continue
		}
		if hide && slices.Contains([]string{"password", "uuid", "username", "obfs-password", "reality-opts", "auth"}, k) {
			if k == "reality-opts" {
				out[k] = map[string]any{"public-key": "••••", "short-id": "••••"}
			} else {
				out[k] = "••••"
			}
			continue
		}
		out[k] = v
	}
	return out
}
func (n Node) Public() Node {
	n.SpiderX = ""
	opts := map[string]any{}
	for _, k := range []string{"udp", "network", "skip-cert-verify", "tls", "flow"} {
		if v, ok := n.Options[k]; ok {
			opts[k] = v
		}
	}
	if n.Options["reality-opts"] != nil {
		opts["reality"] = true
	}
	n.Options = opts
	return n
}
func ValidLabel(s string, max int) bool {
	return utf8.ValidString(s) && s != "" && s == strings.TrimSpace(s) && utf8.RuneCountInString(s) <= max && !strings.ContainsAny(s, ",\r\n\u2028\u2029") && strings.IndexFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control) }) < 0
}
func Tags(ss []string) ([]string, error) {
	out := []string{}
	for _, s := range ss {
		s = strings.TrimSpace(s)
		if s == "" || slices.Contains(out, s) {
			continue
		}
		if !ValidLabel(s, 24) || len(out) >= 16 {
			return nil, errors.New("每个标签限 24 字，最多 16 个")
		}
		out = append(out, s)
	}
	return out, nil
}

var domainPart = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)

func ValidHost(s string) bool {
	if len(s) > 253 || s == "" {
		return false
	}
	if ip, e := netip.ParseAddr(s); e == nil {
		return ip.Zone() == ""
	}
	for _, p := range strings.Split(strings.TrimSuffix(s, "."), ".") {
		if !domainPart.MatchString(p) {
			return false
		}
	}
	return strings.Trim(s, "0123456789.") != ""
}

var uuidRE = regexp.MustCompile(`(?i)^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)
var sidRE = regexp.MustCompile(`^([a-fA-F0-9]{2}){0,8}$`)
var protocolKeys = map[string]string{
	"ss":        "cipher password udp",
	"socks5":    "username password udp tls skip-cert-verify",
	"vmess":     "uuid alterId cipher tls servername network ws-opts grpc-opts udp client-fingerprint skip-cert-verify alpn",
	"trojan":    "password sni network ws-opts grpc-opts udp client-fingerprint skip-cert-verify alpn",
	"anytls":    "password sni udp client-fingerprint skip-cert-verify alpn",
	"vless":     "uuid flow tls servername network ws-opts grpc-opts udp client-fingerprint reality-opts skip-cert-verify alpn packet-encoding",
	"tuic":      "uuid password sni alpn congestion-controller udp-relay-mode skip-cert-verify disable-sni reduce-rtt udp",
	"hysteria2": "password sni alpn skip-cert-verify obfs obfs-password up down udp",
}
var supportedCiphers = []string{"aes-128-gcm", "aes-192-gcm", "aes-256-gcm", "chacha20-ietf-poly1305", "xchacha20-ietf-poly1305", "2022-blake3-aes-128-gcm", "2022-blake3-aes-256-gcm", "2022-blake3-chacha20-poly1305"}

func str(m map[string]any, k string) string { s, _ := m[k].(string); return s }
func cleanValue(s string) bool {
	return len(s) <= 2048 && !strings.ContainsAny(s, "\r\n\x00") && utf8.ValidString(s)
}
func validateKeys(m map[string]any, allowed string) error {
	for key := range m {
		if !slices.Contains(strings.Fields(allowed), key) {
			if !ValidLabel(key, 42) {
				return errors.New("存在不支持的字段")
			}
			return fmt.Errorf("暂不支持字段 %s", key)
		}
	}
	return nil
}
func validateNested(m map[string]any, key string, keys string) error {
	val, ok := m[key]
	if !ok {
		return nil
	}
	obj, ok := val.(map[string]any)
	if !ok {
		return fmt.Errorf("%s 应为对象", key)
	}
	if err := validateKeys(obj, keys); err != nil {
		return err
	}
	for k, v := range obj {
		if k == "headers" {
			if err := validateNested(obj, "headers", "Host"); err != nil {
				return err
			}
			continue
		}
		if s, ok := v.(string); !ok || !cleanValue(s) {
			return fmt.Errorf("请检查 %s 中的 %s", key, k)
		}
	}
	return nil
}

// Check validates an immutable catalog record without modifying its options.
func (n Node) Check() error {
	n.Options = maps.Clone(n.Options)
	return n.Validate()
}
func reservedName(name string) bool {
	return slices.Contains([]string{"DIRECT", "REJECT", "REJECT-DROP", "PASS", "COMPATIBLE", "GLOBAL", "自动选择", "手动选择", "故障转移", "节点选择"}, strings.ToUpper(name))
}
func (n *Node) Validate() error {
	n.Name = strings.TrimSpace(n.Name)
	n.Type = strings.ToLower(strings.TrimSpace(n.Type))
	n.Server = strings.ToLower(strings.TrimSpace(n.Server))
	if !ValidLabel(n.Name, 80) {
		return errors.New("名称须为 1–80 字，不能包含英文逗号或控制字符")
	}
	if reservedName(n.Name) {
		return errors.New("节点名与内置策略冲突")
	}
	if !ValidHost(n.Server) {
		return errors.New("请填写有效的域名或 IP 地址")
	}
	if n.Port < 1 || n.Port > 65535 {
		return errors.New("端口应在 1–65535 之间")
	}
	tags, e := Tags(n.Tags)
	if e != nil {
		return e
	}
	n.Tags = tags
	if n.Groups == nil {
		n.Groups = []string{}
	}
	m := n.Options
	if m == nil {
		m = map[string]any{}
		n.Options = m
	}
	keys, ok := protocolKeys[n.Type]
	if !ok {
		return errors.New("仅支持 VLESS、VMess、Trojan、AnyTLS、SS、SOCKS5、Hysteria2 和 TUIC")
	}
	if err := validateKeys(m, keys); err != nil {
		return err
	}
	if n.SpiderX != "" && (n.Type != "vless" || m["reality-opts"] == nil || !strings.HasPrefix(n.SpiderX, "/") || !cleanValue(n.SpiderX)) {
		return errors.New("spx 仅用于 VLESS REALITY，请填写以 / 开头的路径")
	}
	for k, v := range m {
		switch k {
		case "alterId":
			// JSON persistence can return an integral float, while YAML may use a string.
			a, e := strconv.Atoi(fmt.Sprint(v))
			if e != nil || a < 0 || a > 65535 {
				return errors.New("VMess alterId 必须为 0–65535 之间的整数")
			}
			m[k] = a
		case "udp", "tls", "skip-cert-verify", "disable-sni", "reduce-rtt":
			if _, ok := v.(bool); !ok {
				return fmt.Errorf("%s 应为布尔值", k)
			}
		case "alpn":
			var list []string
			switch a := v.(type) {
			case []any:
				for _, b := range a {
					s, ok := b.(string)
					if !ok {
						return errors.New("alpn 应为字符串列表")
					}
					list = append(list, s)
				}
			case []string:
				list = a
			default:
				return errors.New("alpn 应为列表")
			}
			if len(list) == 0 || len(list) > 8 {
				return errors.New("alpn 数量不正确")
			}
			for _, s := range list {
				if !ValidLabel(s, 60) {
					return errors.New("alpn 取值不正确")
				}
			}
			m[k] = list
		case "ws-opts", "grpc-opts", "reality-opts": // validated below
		default:
			s, ok := v.(string)
			if !ok || !cleanValue(s) || s == "" {
				return fmt.Errorf("请检查 %s 字段，须为非空字符串", k)
			}
		}
	}
	if _, ok := m["udp"]; !ok {
		m["udp"] = true
	}
	if n.Type == "vless" || n.Type == "vmess" || n.Type == "tuic" {
		if !uuidRE.MatchString(str(m, "uuid")) {
			return errors.New("需要有效的 UUID")
		}
		m["uuid"] = strings.ToLower(str(m, "uuid"))
	}
	if slices.Contains([]string{"ss", "tuic", "hysteria2", "trojan", "anytls"}, n.Type) {
		if str(m, "password") == "" {
			return errors.New("缺少密码")
		}
	}
	for _, k := range []string{"sni", "servername"} {
		if s := str(m, k); s != "" && !ValidHost(s) {
			return errors.New("SNI 应为有效的主机名")
		}
	}
	switch n.Type {
	case "ss":
		c := str(m, "cipher")
		if !slices.Contains(supportedCiphers, c) {
			return errors.New("请选择支持的 Shadowsocks 加密方式")
		}
		if strings.HasPrefix(c, "2022-") {
			size := 32
			if strings.Contains(c, "128") {
				size = 16
			}
			for _, v := range strings.Split(str(m, "password"), ":") {
				key, err := base64.StdEncoding.DecodeString(v)
				if err != nil || len(key) != size {
					return errors.New("请检查 SS 2022 密钥的编码及长度")
				}
			}
		}
	case "socks5":
		if (str(m, "username") == "") != (str(m, "password") == "") {
			return errors.New("SOCKS5 用户名和密码需同时填写或留空")
		}
		if m["skip-cert-verify"] == true && m["tls"] != true {
			return errors.New("跳过证书检查需要开启 TLS")
		}
	case "vmess", "trojan", "vless":
		if n.Type == "vmess" {
			if m["alterId"] == nil {
				m["alterId"] = 0
			}
			if m["cipher"] == nil {
				m["cipher"] = "auto"
			}
			if !slices.Contains([]string{"auto", "aes-128-gcm", "chacha20-poly1305", "none", "zero"}, str(m, "cipher")) {
				return errors.New("不支持该 VMess 加密方式")
			}
			if m["tls"] == false {
				delete(m, "tls")
			}
		}
		if !slices.Contains([]string{"", "xtls-rprx-vision"}, str(m, "flow")) {
			return errors.New("暂不支持该 flow")
		}
		if !slices.Contains([]string{"", "xudp", "packetaddr"}, str(m, "packet-encoding")) {
			return errors.New("暂不支持该 packet-encoding")
		}
		transport := str(m, "network")
		if transport == "" {
			transport = "tcp"
			m["network"] = "tcp"
		}
		if !slices.Contains([]string{"tcp", "ws", "grpc"}, transport) {
			return errors.New("仅支持 TCP、WebSocket、gRPC 传输")
		}
		if str(m, "flow") != "" && (m["tls"] != true || transport != "tcp") {
			return errors.New("Vision 需要 TCP 和 TLS")
		}
		if transport != "ws" && m["ws-opts"] != nil || transport != "grpc" && m["grpc-opts"] != nil {
			return errors.New("传输方式与参数不匹配")
		}
		if err := validateNested(m, "ws-opts", "path headers"); err != nil {
			return err
		}
		if err := validateNested(m, "grpc-opts", "grpc-service-name"); err != nil {
			return err
		}
		if err := validateNested(m, "reality-opts", "public-key short-id"); err != nil {
			return err
		}
		if n.Type != "trojan" && m["tls"] != true && (m["reality-opts"] != nil || m["alpn"] != nil || m["servername"] != nil || m["skip-cert-verify"] == true || m["client-fingerprint"] != nil) {
			return errors.New("请先启用 TLS")
		}
		if reality, ok := m["reality-opts"].(map[string]any); ok {
			b, e := base64.RawURLEncoding.DecodeString(str(reality, "public-key"))
			if e != nil || len(b) != 32 {
				return errors.New("REALITY 公钥 pbk 无效，请检查是否为 43 个字符的 Base64URL 文本")
			}
			if !sidRE.MatchString(str(reality, "short-id")) {
				return errors.New("REALITY 的 Short ID（sid）应为偶数位十六进制字符，最长 16 位")
			}
			if str(m, "servername") == "" {
				return errors.New("REALITY 缺少 SNI，请检查 sni 或 peer")
			}
			if str(m, "client-fingerprint") == "" {
				return errors.New("REALITY 缺少客户端指纹，请检查 fp 或 fingerprint")
			}
		}
	case "hysteria2":
		if str(m, "obfs") != "" || str(m, "obfs-password") != "" {
			if str(m, "obfs") != "salamander" || str(m, "obfs-password") == "" {
				return errors.New("混淆需要 salamander 及对应密码")
			}
		}
	case "tuic":
		if !slices.Contains([]string{"", "bbr", "cubic", "new_reno"}, str(m, "congestion-controller")) {
			return errors.New("不支持的拥塞控制选项")
		}
		if !slices.Contains([]string{"", "native", "quic"}, str(m, "udp-relay-mode")) {
			return errors.New("不支持的 UDP 模式")
		}
	}
	return nil
}
func fromProxy(p map[string]any) (Node, error) {
	n := Node{Name: str(p, "name"), Type: str(p, "type"), Server: str(p, "server"), Options: p, Source: "yaml"}
	n.Port, _ = strconv.Atoi(fmt.Sprint(p["port"]))
	for _, k := range []string{"name", "type", "server", "port"} {
		delete(p, k)
	}
	err := n.Validate()
	return n, err
}
