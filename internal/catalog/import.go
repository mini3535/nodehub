package catalog

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

type Source struct {
	Line   int
	Remote bool
	Data   []byte
}

type ImportRow struct {
	SourceLine int    `json:"sourceLine,omitempty"`
	Index      int    `json:"index"`
	Line       int    `json:"line"`
	Name       string `json:"name"`
	Type       string `json:"type"`
	Status     string `json:"status"`
	Message    string `json:"message"`
	Node       Node   `json:"-"`
}

// ParseImport examines only proxies or outbounds. In particular, a provider URL,
// DNS setting or remote rule in an imported file is never evaluated.
func ParseImport(data string, existing []Node) ([]ImportRow, error) {
	return ParseEntries(data, existing, false)
}

// ParseEntries allocates the same names during preview and commit.
// A different label never turns an exact duplicate into a new node.
func ParseEntries(data string, existing []Node, rename bool) ([]ImportRow, error) {
	return ParseSources([]Source{{Line: 1, Data: []byte(data)}}, existing, rename)
}

// AvailableName gives a colliding name a deterministic suffix within the label limit.
func AvailableName(base string, names map[string]bool, next map[string]int) string {
	if !names[base] {
		return base
	}
	stem := []rune(base)
	for i := max(2, next[base]); ; i++ {
		suffix := fmt.Sprintf(" (%d)", i)
		candidate := string(stem[:min(len(stem), 80-len(suffix))]) + suffix
		if !names[candidate] {
			next[base] = i + 1
			return candidate
		}
	}
}

func ParseSources(sources []Source, existing []Node, rename bool) ([]ImportRow, error) {
	size := 0
	for _, source := range sources {
		size += len(source.Data)
	}
	if size > 2<<20 {
		return nil, errors.New("输入总量不能超过 2 MiB")
	}
	fingerprints := map[string]string{}
	names := map[string]bool{}
	next := map[string]int{}
	for _, n := range existing {
		fingerprints[n.Fingerprint()] = n.Name
		names[n.Name] = true
	}
	rows := []ImportRow{}
	add := func(line int, n Node, err error) {
		row := ImportRow{Index: len(rows) + 1, Line: line, Name: n.Name, Type: n.Type, Node: n, Status: "ready", Message: "可导入"}
		if err != nil {
			row.Name = ""
			row.Type = ""
			row.Status = "error"
			row.Message = err.Error()
		} else if other, ok := fingerprints[n.Fingerprint()]; ok {
			row.Status = "duplicate"
			row.Message = "与「" + other + "」参数相同"
		} else if names[n.Name] && !rename {
			row.Status = "error"
			row.Message = "已有同名节点，请改名后导入"
		} else {
			if names[n.Name] {
				n.Name = AvailableName(n.Name, names, next)
				row.Name, row.Node.Name = n.Name, n.Name
				row.Message = "同名，已自动重命名"
			}
			if n.SpiderX != "" {
				row.Message += " · spx 仅在分享链接和 Base64 中保留"
			}
			names[n.Name] = true
			fingerprints[n.Fingerprint()] = n.Name
		}
		rows = append(rows, row)
	}
	for _, source := range sources {
		start := len(rows)
		e := parseSource(string(source.Data), func(line int, n Node, err error) {
			if len(rows) > MaxNodes {
				return
			}
			if !source.Remote {
				line += source.Line - 1
			}
			add(line, n, err)
			if source.Remote {
				rows[len(rows)-1].SourceLine = source.Line
			}
		})
		if len(rows) > MaxNodes {
			return nil, errors.New("单次最多导入 3000 条")
		}
		if e != nil || len(rows) == start {
			if e == nil {
				e = errors.New("没有可识别的节点")
			}
			if source.Remote {
				return nil, fmt.Errorf("第 %d 行的订阅无法解析，%w", source.Line, e)
			}
			return nil, e
		}
	}
	if len(rows) == 0 {
		return nil, errors.New("没有可识别的节点")
	}
	return rows, nil
}
func parseSource(data string, add func(int, Node, error)) error {
	count := 0
	data = strings.TrimPrefix(data, "\ufeff")
	if strings.TrimSpace(data) == "" {
		return errors.New("请粘贴链接或 YAML 配置")
	}
	first := ""
	for line := range strings.SplitSeq(data, "\n") {
		s := strings.TrimSpace(line)
		if s != "" && !strings.HasPrefix(s, "#") {
			first = s
			break
		}
	}
	isURI := func(s string) bool {
		i := strings.Index(s, "://")
		return i > 0 && i <= 16 && !strings.ContainsAny(s[:i], " \t:")
	}
	if !isURI(first) && !strings.ContainsAny(data, ":{}[") {
		if decoded, ok := decode64(strings.TrimSpace(data)); ok {
			decoded = strings.TrimPrefix(decoded, "\ufeff")
			for line := range strings.SplitSeq(decoded, "\n") {
				line = strings.TrimSpace(line)
				if line == "" || strings.HasPrefix(line, "#") {
					continue
				}
				if isURI(line) {
					data, first = decoded, line
				}
				break
			}
		}
	}
	if isURI(first) || !strings.ContainsAny(first, ":{[") && strings.Contains(data, "://") && !strings.HasPrefix(first, "-") {
		i := 0
		for line := range strings.SplitSeq(data, "\n") {
			i++
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			if count >= MaxNodes {
				return errors.New("单次最多导入 3000 条")
			}
			n, err := ParseLink(line)
			add(i, n, err)
			count++
		}
	} else {
		dec := yaml.NewDecoder(strings.NewReader(data))
		var doc yaml.Node
		if dec.Decode(&doc) != nil || len(doc.Content) != 1 || dec.Decode(new(yaml.Node)) != io.EOF {
			return errors.New("请提供单份有效 YAML、sing-box JSON 或每行一个节点链接")
		}
		root := doc.Content[0]
		var proxies *yaml.Node
		singbox := false
		if root.Kind == yaml.SequenceNode {
			proxies = root
		} else if root.Kind == yaml.MappingNode {
			for i := 0; i+1 < len(root.Content); i += 2 {
				if key := root.Content[i].Value; key == "proxies" || key == "outbounds" {
					singbox = key == "outbounds"
					if proxies != nil {
						return errors.New("请仅提供一个 proxies 或 outbounds 列表")
					}
					proxies = root.Content[i+1]
				}
			}
		}
		if proxies == nil || proxies.Kind != yaml.SequenceNode {
			return errors.New("未发现节点列表。请提供节点链接、Mihomo proxies 或 sing-box outbounds")
		}
		if !singbox && len(proxies.Content) > MaxNodes {
			return errors.New("单次最多导入 3000 条")
		}
		for _, v := range proxies.Content {
			if singbox && ignoreSingGroup(v) {
				continue
			}
			count++
			if count > MaxNodes {
				return errors.New("单次最多导入 3000 条")
			}
			var obj map[string]any
			if v.Kind != yaml.MappingNode || !safeYAML(v, 0) || v.Decode(&obj) != nil {
				add(v.Line, Node{}, errors.New("请检查节点条目，暂不支持锚点、引用和复杂对象"))
				continue
			}
			if singbox {
				n, e := fromSingOutbound(obj)
				add(v.Line, n, e)
			} else {
				n, e := fromProxy(obj)
				add(v.Line, n, e)
			}
		}
	}
	return nil
}
func safeYAML(n *yaml.Node, depth int) bool {
	if depth > 7 || n.Anchor != "" || n.Kind == yaml.AliasNode || len(n.Content) > 100 || len(n.Value) > 4096 {
		return false
	}
	if n.Kind == yaml.ScalarNode && !slices.Contains([]string{"!!str", "!!bool", "!!int", "!!null"}, n.ShortTag()) {
		return false
	}
	for _, c := range n.Content {
		if !safeYAML(c, depth+1) {
			return false
		}
	}
	return true
}
func decode64(s string) (string, bool) {
	for _, enc := range []*base64.Encoding{base64.RawURLEncoding, base64.URLEncoding, base64.RawStdEncoding, base64.StdEncoding} {
		if b, err := enc.DecodeString(s); err == nil {
			return string(b), true
		}
	}
	return "", false
}

func ParseLink(raw string) (Node, error) {
	var n Node
	invalid := errors.New("链接格式错误，请检查协议、地址和端口")
	if len(raw) > 16384 {
		return n, errors.New("单条链接过长")
	}
	if scheme, body, ok := strings.Cut(raw, "://"); ok {
		scheme = strings.ToLower(scheme)
		if scheme == "vmess" && !strings.Contains(body, "@") {
			return parseVMess(body)
		}
		if scheme == "vless" {
			var err error
			body, err = vlessBody(body)
			if err != nil {
				return n, err
			}
		}
		raw = scheme + "://" + body
	}
	if strings.HasPrefix(raw, "https://") || strings.HasPrefix(raw, "http://") {
		return n, errors.New("这是远程地址。请粘贴订阅内容或上传下载好的文件")
	}
	// SIP002 accepts both encoded userinfo and the older single base64 string.
	if strings.HasPrefix(raw, "ss://") {
		body, fragment, has := strings.Cut(raw[5:], "#")
		if !strings.Contains(body, "@") {
			plain, ok := decode64(strings.TrimSuffix(body, "/"))
			if !ok {
				return n, invalid
			}
			i := strings.LastIndexByte(plain, '@')
			if i <= 0 {
				return n, invalid
			}
			raw = "ss://" + base64.RawURLEncoding.EncodeToString([]byte(plain[:i])) + plain[i:]
			if has {
				raw += "#" + fragment
			}
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.Port() == "" || (u.Path != "" && u.Path != "/") {
		return n, invalid
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return n, errors.New("链接参数编码无效，请重新复制完整的分享链接")
	}
	for _, values := range query {
		if len(values) > 1 {
			return n, errors.New("链接包含重复选项")
		}
	}
	if u.Scheme == "vless" {
		if err := normalizeVLESS(u, query); err != nil {
			return n, err
		}
	}
	m := map[string]any{}
	n = Node{Name: u.Fragment, Type: strings.ToLower(u.Scheme), Server: u.Hostname(), Options: m, Source: "link"}
	n.Port, _ = strconv.Atoi(u.Port())
	if n.Name == "" {
		n.Name = u.Hostname() + " · " + u.Port()
	}
	user := u.User.Username()
	password, hasPassword := u.User.Password()
	get := func(k string) string { v := query.Get(k); delete(query, k); return v }
	put := func(key, s string) {
		if s != "" {
			m[key] = s
		}
	}
	boolean := func(k, key string) error {
		if s := get(k); s != "" {
			b, e := strconv.ParseBool(s)
			if e != nil {
				return fmt.Errorf("请检查 %s 的布尔值", k)
			}
			m[key] = b
		}
		return nil
	}
	if err := boolean("udp", "udp"); err != nil {
		return n, err
	}
	switch n.Type {
	case "ss":
		if !hasPassword {
			plain, ok := decode64(user)
			if !ok {
				return n, invalid
			}
			user, password, hasPassword = strings.Cut(plain, ":")
			if !hasPassword {
				return n, invalid
			}
		}
		m["cipher"] = user
		m["password"] = password
	case "socks", "socks5":
		n.Type = "socks5"
		if user != "" && !hasPassword {
			if decoded, ok := decode64(user); ok && strings.Contains(decoded, ":") {
				user, password, _ = strings.Cut(decoded, ":")
			}
		}
		put("username", user)
		put("password", password)
		if err := boolean("tls", "tls"); err != nil {
			return n, err
		}
	case "trojan", "anytls":
		if hasPassword {
			if n.Type == "anytls" && user != "" {
				return n, errors.New("AnyTLS 请使用单独的密码，特殊字符请用百分号编码")
			}
			if n.Type == "trojan" {
				user += ":" + password
			} else {
				user = password
			}
		}
		m["password"] = user
		if security := get("security"); security != "" && security != "tls" {
			return n, errors.New("该协议仅支持 TLS")
		}
		put("sni", get("sni"))
		if m["sni"] == nil {
			put("sni", get("peer"))
		}
		put("client-fingerprint", get("fp"))
		if n.Type == "trojan" {
			if err := readTransport(m, get); err != nil {
				return n, err
			}
		}
	case "vless", "vmess":
		if hasPassword {
			return n, invalid
		}
		m["uuid"] = user
		if enc := get("encryption"); n.Type == "vmess" {
			put("cipher", enc)
			if aid := get("alterId"); aid != "" {
				m["alterId"] = aid
			}
		} else if enc != "" && enc != "none" {
			return n, errors.New("不支持该 VLESS encryption")
		}
		security := get("security")
		if !slices.Contains([]string{"", "none", "tls", "reality"}, security) {
			return n, errors.New("不支持该安全选项")
		}
		if security == "tls" || security == "reality" {
			m["tls"] = true
		}
		put("servername", get("sni"))
		put("client-fingerprint", get("fp"))
		put("flow", get("flow"))
		put("packet-encoding", get("packetEncoding"))
		if security == "reality" {
			if n.Type != "vless" {
				return n, errors.New("仅支持 VLESS REALITY")
			}
			m["reality-opts"] = map[string]any{"public-key": get("pbk"), "short-id": get("sid")}
			n.SpiderX = get("spx")
		}
		if err := readTransport(m, get); err != nil {
			return n, err
		}
	case "hy2", "hysteria2":
		n.Type = "hysteria2"
		if hasPassword {
			user += ":" + password
		}
		m["password"] = user
		put("sni", get("sni"))
		put("obfs", get("obfs"))
		put("obfs-password", get("obfs-password"))
		put("up", get("up"))
		put("down", get("down"))
	case "tuic":
		m["uuid"] = user
		m["password"] = password
		put("sni", get("sni"))
		put("congestion-controller", get("congestion_control"))
		put("udp-relay-mode", get("udp_relay_mode"))
		if err := boolean("disable_sni", "disable-sni"); err != nil {
			return n, err
		}
		if err := boolean("zero_rtt_handshake", "reduce-rtt"); err != nil {
			return n, err
		}
	default:
		return n, errors.New("未支持的链接协议。远程订阅地址不会被自动请求")
	}
	if s := get("alpn"); s != "" {
		m["alpn"] = strings.Split(s, ",")
	}
	for _, k := range []string{"insecure", "allowInsecure", "skip-cert-verify"} {
		if _, exists := m["skip-cert-verify"]; exists && query.Has(k) {
			return n, errors.New("链接包含重复的证书验证选项")
		}
		if err := boolean(k, "skip-cert-verify"); err != nil {
			return n, err
		}
	}
	if len(query) > 0 {
		for _, k := range []string{"spx", "pbk", "sid", "plugin", "path", "host", "mode", "serviceName", "headerType", "authority", "extra", "pinSHA256", "mport", "ports", "ech", "pqv"} {
			if query.Has(k) {
				return n, fmt.Errorf("该协议或传输方式暂不支持参数 %s，请核对来源", k)
			}
		}
		return n, errors.New("链接含暂不支持的参数，请核对来源或改用 YAML")
	}
	err = n.Validate()
	return n, err
}

// Only consume options that can be represented by the selected transport.
// The caller reports other non-empty parameters instead of dropping them.
func readTransport(m map[string]any, get func(string) string) error {
	network := strings.ToLower(get("type"))
	if network == "" || network == "raw" {
		network = "tcp"
	}
	m["network"] = network
	switch network {
	case "ws":
		opts := map[string]any{}
		if path := get("path"); path != "" {
			opts["path"] = path
		}
		if host := get("host"); host != "" {
			opts["headers"] = map[string]any{"Host": host}
		}
		if len(opts) > 0 {
			m["ws-opts"] = opts
		}
	case "grpc":
		if mode := get("mode"); mode != "" && mode != "gun" {
			return errors.New("仅支持单连接 gRPC 模式")
		}
		if service := get("serviceName"); service != "" {
			m["grpc-opts"] = map[string]any{"grpc-service-name": service}
		}
	case "tcp":
		if header := get("headerType"); header != "" && header != "none" {
			return errors.New("不支持该 TCP headerType")
		}
	default:
		return errors.New("仅支持 TCP、WebSocket、gRPC 传输")
	}
	return nil
}
