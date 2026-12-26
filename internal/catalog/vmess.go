package catalog

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The older VMess format wraps a flat JSON object in Base64. Decode one
// field at a time to reject duplicate keys, nested data, and ambiguous types.
func parseVMess(body string) (Node, error) {
	var n Node
	invalid := errors.New("请检查 VMess v2 的 Base64、JSON 与字段类型")
	encoded, fragment, _ := strings.Cut(body, "#")
	text, ok := decode64(encoded)
	if !ok || !utf8.ValidString(text) {
		return n, invalid
	}
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	if token, e := dec.Token(); e != nil || token != json.Delim('{') {
		return n, invalid
	}
	values := map[string]string{}
	for dec.More() {
		key, e := dec.Token()
		name, ok := key.(string)
		if e != nil || !ok {
			return n, invalid
		}
		if _, exists := values[name]; exists {
			return n, errors.New("VMess 含重复参数")
		}
		token, e := dec.Token()
		if e != nil {
			return n, invalid
		}
		var s string
		switch v := token.(type) {
		case string:
			s = v
		case json.Number:
			if name != "port" && name != "aid" && name != "v" && name != "allowInsecure" && name != "udp" {
				return n, invalid
			}
			s = v.String()
		case bool:
			if name != "allowInsecure" && name != "udp" {
				return n, invalid
			}
			s = strconv.FormatBool(v)
		default:
			return n, invalid
		}
		if !slices.Contains([]string{"v", "ps", "add", "port", "id", "aid", "scy", "net", "type", "host", "path", "tls", "sni", "alpn", "fp", "allowInsecure", "udp"}, name) && s != "" {
			return n, errors.New("VMess 链接含暂不支持的字段")
		}
		values[name] = s
	}
	if t, e := dec.Token(); e != nil || t != json.Delim('}') || dec.Decode(new(any)) != io.EOF {
		return n, invalid
	}
	if v := values["v"]; v != "" && v != "2" {
		return n, errors.New("请使用 VMess v2 分享链接")
	}
	if header := values["type"]; header != "" && header != "none" && !(header == "gun" && values["net"] == "grpc") {
		return n, errors.New("不支持该 VMess 伪装类型")
	}
	m := map[string]any{"uuid": values["id"]}
	n = Node{Type: "vmess", Name: values["ps"], Server: values["add"], Options: m, Source: "link"}
	var err error
	n.Port, err = strconv.Atoi(values["port"])
	if err != nil {
		return n, invalid
	}
	if fragment != "" {
		n.Name, err = url.PathUnescape(fragment)
		if err != nil {
			return n, invalid
		}
	}
	if n.Name == "" {
		n.Name = n.Server + " · " + values["port"]
	}
	for src, dst := range map[string]string{"aid": "alterId", "scy": "cipher", "sni": "servername", "fp": "client-fingerprint"} {
		if values[src] != "" {
			m[dst] = values[src]
		}
	}
	switch strings.ToLower(values["tls"]) {
	case "tls":
		m["tls"] = true
	case "none", "":
	default:
		return n, errors.New("不支持该 VMess 安全选项")
	}
	if alpn := values["alpn"]; alpn != "" {
		m["alpn"] = strings.Split(alpn, ",")
	}
	for src, dst := range map[string]string{"allowInsecure": "skip-cert-verify", "udp": "udp"} {
		if v := values[src]; v != "" {
			flag, e := strconv.ParseBool(v)
			if e != nil {
				return n, invalid
			}
			m[dst] = flag
		}
	}
	query := map[string]string{"type": strings.ToLower(values["net"]), "host": values["host"], "path": values["path"]}
	if query["type"] == "grpc" {
		query["serviceName"] = query["path"]
		delete(query, "path")
	}
	if e := readTransport(m, func(k string) string { v := query[k]; delete(query, k); return v }); e != nil {
		return n, e
	}
	for _, v := range query {
		if v != "" {
			return n, errors.New("请检查 VMess 的传输方式与 host、path")
		}
	}
	err = n.Validate()
	return n, err
}
func vmessLink(n Node) string {
	m := n.Options
	v := map[string]string{"v": "2", "ps": n.Name, "add": n.Server, "port": strconv.Itoa(n.Port), "id": str(m, "uuid"), "aid": fmt.Sprint(m["alterId"]), "net": str(m, "network"), "scy": str(m, "cipher"), "type": "none", "tls": "", "host": "", "path": "", "sni": str(m, "servername"), "fp": str(m, "client-fingerprint")}
	if m["tls"] == true {
		v["tls"] = "tls"
	}
	if m["udp"] == false {
		v["udp"] = "0"
	}
	if flag, ok := m["skip-cert-verify"].(bool); ok {
		v["allowInsecure"] = strconv.FormatBool(flag)
	}
	if alpn, ok := m["alpn"].([]string); ok {
		v["alpn"] = strings.Join(alpn, ",")
	}
	if ws := object(m, "ws-opts"); ws != nil {
		v["path"] = str(ws, "path")
		v["host"] = str(object(ws, "headers"), "Host")
	}
	if rpc := object(m, "grpc-opts"); rpc != nil {
		v["path"] = str(rpc, "grpc-service-name")
		v["type"] = "gun"
	}
	raw, _ := json.Marshal(v)
	return "vmess://" + base64.StdEncoding.EncodeToString(raw)
}
