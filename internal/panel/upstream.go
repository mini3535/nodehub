package panel

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"nodehub/internal/catalog"
)

const inputLimit = 2 << 20
const maxUpstreams = 8
const sourceLifetime = 10 * time.Minute

// A fetch is a separate, authenticated operation, never a side effect of
// loading a YAML document, opening the page, or requesting a device URL.
type sourceSession struct {
	owner   string
	expires time.Time
	sources []catalog.Source
	timer   *time.Timer
}
type sourceStore struct {
	mu    sync.Mutex
	items map[string]sourceSession
	slots chan struct{}
	fetch func(context.Context, *url.URL, int) ([]byte, error)
}

func newSources() *sourceStore {
	return &sourceStore{items: make(map[string]sourceSession), slots: make(chan struct{}, 2), fetch: fetchSubscription}
}
func (c *sourceStore) remember(owner string, sources []catalog.Source) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.items) >= 4 {
		var oldest string
		for k, v := range c.items {
			if oldest == "" || v.expires.Before(c.items[oldest].expires) {
				oldest = k
			}
		}
		c.items[oldest].timer.Stop()
		delete(c.items, oldest)
	}
	key := newToken()
	timer := time.AfterFunc(sourceLifetime, func() { c.mu.Lock(); defer c.mu.Unlock(); delete(c.items, key) })
	c.items[key] = sourceSession{owner, time.Now().Add(sourceLifetime), sources, timer}
	return key
}
func (c *sourceStore) forgetOwner(owner string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, item := range c.items {
		if owner == "" || item.owner == owner {
			item.timer.Stop()
			delete(c.items, k)
		}
	}
}
func (c *sourceStore) access(owner, key string, remove bool) ([]catalog.Source, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	item, ok := c.items[key]
	if !ok || owner != item.owner || !time.Now().Before(item.expires) {
		return nil, bad("临时内容已过期，请重新读取订阅")
	}
	if remove {
		item.timer.Stop()
		delete(c.items, key)
	}
	return item.sources, nil
}
func (s *Site) sourceOwner(r *http.Request) string {
	if s.store.opt.Demo {
		return "local-demo"
	}
	cookie, _ := r.Cookie(sessionName)
	if cookie == nil {
		return ""
	}
	return digest(cookie.Value)
}

var reservedNetworks = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("168.63.129.16/32"),
	netip.MustParsePrefix("2001::/23"), netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"), netip.MustParsePrefix("3fff::/20"),
}
var globalIPv6 = netip.MustParsePrefix("2000::/3")

func publicEndpoint(ip netip.Addr) bool {
	ip = ip.Unmap()
	if ip.Zone() != "" || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Is6() && !globalIPv6.Contains(ip) {
		return false
	}
	for _, prefix := range reservedNetworks {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}
func subscriptionURL(raw string) (*url.URL, error) {
	invalid := bad("仅支持公网 HTTPS 订阅地址，不支持账户信息、片段或本地地址")
	if len(raw) > 8192 || strings.ContainsAny(raw, "#\r\n\t ") {
		return nil, invalid
	}
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "https" || u.User != nil || !catalog.ValidHost(u.Hostname()) || strings.HasSuffix(u.Host, ":") {
		return nil, invalid
	}
	if port := u.Port(); port != "" {
		p, e := strconv.Atoi(port)
		if e != nil || p < 1 || p > 65535 {
			return nil, invalid
		}
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if ip, e := netip.ParseAddr(host); e == nil {
		if !publicEndpoint(ip) {
			return nil, invalid
		}
	} else {
		if !strings.Contains(host, ".") {
			return nil, invalid
		}
		for _, suffix := range []string{".localhost", ".local", ".internal", ".lan", ".home.arpa", ".onion"} {
			if strings.HasSuffix(host, suffix) {
				return nil, invalid
			}
		}
	}
	return u, nil
}

// Resolve exactly once, check the whole answer and dial numeric addresses.
// TLS still verifies the hostname supplied in the original HTTPS URL.
func dialPublic(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, e := net.SplitHostPort(address)
	if e != nil {
		return nil, e
	}
	ips, e := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if e != nil || len(ips) == 0 {
		return nil, errors.New("resolution failed")
	}
	for _, ip := range ips {
		if !publicEndpoint(ip) {
			return nil, errors.New("non-public endpoint")
		}
	}
	dialer := net.Dialer{Timeout: 4 * time.Second}
	for _, ip := range ips {
		conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.Unmap().String(), port))
		if err == nil {
			return conn, nil
		}
		if ctx.Err() != nil {
			break
		}
	}
	return nil, errors.New("could not connect")
}
func fetchSubscription(ctx context.Context, u *url.URL, remaining int) ([]byte, error) {
	transport := &http.Transport{DialContext: dialPublic, DisableKeepAlives: true, MaxResponseHeaderBytes: 32 << 10, TLSHandshakeTimeout: 5 * time.Second}
	defer transport.CloseIdleConnections()
	return readHTTPS(ctx, u, remaining, transport)
}
func readHTTPS(ctx context.Context, u *url.URL, remaining int, transport http.RoundTripper) ([]byte, error) {
	client := &http.Client{Transport: transport, Timeout: 9 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if e != nil {
		return nil, bad("订阅地址无效")
	}
	req.Header.Set("User-Agent", "NodeHub/"+Version+" (Mihomo)")
	req.Header.Set("Accept", "application/yaml, text/yaml, text/plain, */*;q=0.1")
	res, e := client.Do(req)
	// Do not surface Go's url.Error. Its string includes the private URL.
	if e != nil {
		return nil, bad("读取失败，请检查公网地址、TLS 证书和网络")
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 && res.StatusCode < 400 {
		return nil, bad("请直接使用最终的 HTTPS 地址，不自动跟随跳转")
	}
	if res.StatusCode != 200 {
		return nil, bad(fmt.Sprintf("上游返回 HTTP %d", res.StatusCode))
	}
	if strings.HasPrefix(strings.ToLower(res.Header.Get("Content-Type")), "text/html") {
		return nil, bad("上游返回网页，请提供订阅内容地址")
	}
	if res.ContentLength > int64(remaining) {
		return nil, bad("订阅总量超过 2 MiB")
	}
	data, e := io.ReadAll(io.LimitReader(res.Body, int64(remaining)+1))
	if e != nil || len(data) == 0 {
		return nil, bad("订阅为空或未能完整读取")
	}
	if len(data) > remaining {
		return nil, bad("订阅总量超过 2 MiB")
	}
	return data, nil
}

// Lines are explicitly approved by the UI. Only these top-level URL lines
// can initiate requests. Never follow references in the returned content.
func (c *sourceStore) read(ctx context.Context, text string, lines []int) ([]catalog.Source, error) {
	if len(text) > inputLimit || len(lines) == 0 || len(lines) > maxUpstreams {
		return nil, bad("最多合并 8 个订阅，输入总量不超过 2 MiB")
	}
	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
	default:
		return nil, bad("已有两个读取任务，请稍后重试")
	}
	ctx, cancel := context.WithTimeout(ctx, 23*time.Second)
	defer cancel()
	var sources []catalog.Source
	urls := map[int]*url.URL{}
	var local strings.Builder
	start, row, used := 0, 0, 0
	flush := func() {
		if start > 0 {
			p := []byte(local.String())
			sources = append(sources, catalog.Source{Line: start, Data: p})
			used += len(p)
			local.Reset()
			start = 0
		}
	}
	for line := range strings.SplitSeq(strings.TrimPrefix(text, "\ufeff"), "\n") {
		row++
		v := strings.TrimSpace(line)
		if len(lines) > 0 && row == lines[0] {
			flush()
			u, err := subscriptionURL(v)
			if err != nil {
				return nil, bad(fmt.Sprintf("第 %d 行，%s", row, err))
			}
			urls[row] = u
			sources = append(sources, catalog.Source{Line: row, Remote: true})
			lines = lines[1:]
			continue
		}
		if start == 0 && (v == "" || strings.HasPrefix(v, "#")) {
			continue
		}
		if start == 0 {
			start = row
		} else {
			local.WriteByte('\n')
		}
		local.WriteString(line)
	}
	flush()
	if len(lines) > 0 {
		return nil, bad("订阅行号发生变化，请重新检查")
	}
	for i, source := range sources {
		if !source.Remote {
			continue
		}
		if used >= inputLimit {
			return nil, bad("订阅总量超过 2 MiB")
		}
		data, e := c.fetch(ctx, urls[source.Line], inputLimit-used)
		if e != nil {
			var safe bad
			if !errors.As(e, &safe) {
				safe = "订阅读取失败"
			}
			return nil, bad(fmt.Sprintf("第 %d 行，%s", source.Line, safe))
		}
		used += len(data)
		if used > inputLimit {
			return nil, bad("订阅总量超过 2 MiB")
		}
		sources[i].Data = data
	}
	return sources, nil
}
