package catalog

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// Some clients encode just the authority as Base64([none:]UUID@host:port).
// Keep the outer query and fragment separate. Never interpret decoded bytes
// as options, a nested link or a second node.
func vlessBody(body string) (string, error) {
	end := strings.IndexAny(body, "?#")
	if end < 0 {
		end = len(body)
	}
	authority := body[:end]
	if strings.Contains(authority, "@") {
		return body, nil
	}
	encoded, err := url.PathUnescape(strings.TrimSuffix(authority, "/"))
	if err != nil || strings.ContainsAny(encoded, "\r\n") {
		return "", errors.New("VLESS 地址编码无效，请重新复制完整的分享链接")
	}
	decoded, ok := decode64(encoded)
	if !ok {
		return "", errors.New("VLESS 地址缺少 @ 或 Base64 编码不完整，请重新复制分享链接")
	}
	user, address, ok := strings.Cut(decoded, "@")
	if !ok {
		return "", errors.New("VLESS 解码后缺少 UUID 或服务器地址")
	}
	user = strings.TrimPrefix(user, "none:")
	if !uuidRE.MatchString(user) {
		return "", errors.New("VLESS 编码地址应使用 UUID 或 none:UUID")
	}
	host, port, err := net.SplitHostPort(address)
	if err != nil || !ValidHost(host) {
		return "", errors.New("VLESS 解码后地址或端口无效，请检查分享链接")
	}
	if p, err := strconv.ParseUint(port, 10, 16); err != nil || p == 0 {
		return "", errors.New("VLESS 端口应在 1–65535 之间")
	}
	return user + "@" + net.JoinHostPort(host, port) + body[end:], nil
}

// Normalize alternate VLESS fields before the regular transport and node
// checks. A conflicting alias must never silently change how a node connects.
func normalizeVLESS(u *url.URL, q url.Values) error {
	alias := func(from, to, value string) error {
		if q.Has(to) && q.Get(to) != value {
			return fmt.Errorf("VLESS 的 %s 与 %s 设置冲突", from, to)
		}
		q.Del(from)
		q.Set(to, value)
		return nil
	}
	for _, pair := range [][2]string{{"remark", "remarks"}, {"peer", "sni"}, {"fingerprint", "fp"}, {"client-fingerprint", "fp"}} {
		if q.Has(pair[0]) {
			if err := alias(pair[0], pair[1], q.Get(pair[0])); err != nil {
				return err
			}
		}
	}
	if u.Fragment == "" {
		u.Fragment = q.Get("remarks")
	}
	q.Del("remarks")
	if q.Has("xtls") {
		flow := ""
		switch q.Get("xtls") {
		case "0":
		case "2", "xtls-rprx-vision":
			flow = "xtls-rprx-vision"
		case "1":
			return errors.New("暂不支持 xtls=1 的旧版 Direct 模式，请核对服务端的 flow 设置")
		default:
			return errors.New("不支持该 VLESS xtls 值，请核对服务端的 flow 设置")
		}
		if err := alias("xtls", "flow", flow); err != nil {
			return err
		}
	}
	if q.Has("pbk") {
		if security := q.Get("security"); security != "" && security != "reality" {
			return errors.New("VLESS 的 REALITY 公钥与 security 设置冲突")
		}
		q.Set("security", "reality")
	}
	if q.Has("tls") {
		tls, err := strconv.ParseBool(q.Get("tls"))
		if err != nil {
			return errors.New("VLESS 的 tls 应为 1、0、true 或 false")
		}
		q.Del("tls")
		security := q.Get("security")
		if security == "" && tls {
			q.Set("security", "tls")
		} else if tls != (security == "tls" || security == "reality") {
			return errors.New("VLESS 的 tls 与 security 设置冲突")
		}
	}
	if (q.Get("security") == "reality" || q.Has("sid") || q.Has("spx")) && q.Get("pbk") == "" {
		return errors.New("VLESS REALITY 缺少公钥 pbk，请重新复制完整的分享链接")
	}
	return nil
}
