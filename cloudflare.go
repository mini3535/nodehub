package main

// Browser authorization and refresh are performed by the unmodified official
// Cloudflare CLI, including credential storage and rotation.
import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/libdns/libdns"
)

const cloudflareNode = "/usr/local/bin/node"
const cloudflareCLI = "/opt/cloudflare/node_modules/cf/bin/cf"

var cloudflareMu sync.Mutex
var cloudflareID = regexp.MustCompile("^[a-f0-9]{32}$")

// All invocations share one lock so rotating refresh credentials cannot race.
func cfCommand(ctx context.Context, dir string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, cloudflareNode, append([]string{cloudflareCLI}, args...)...)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "HOME=" + dir, "XDG_CONFIG_HOME=" + filepath.Join(dir, "config"), "CLOUDFLARE_AUTH_USE_KEYRING=false", "CF_SEND_TELEMETRY=false", "DO_NOT_TRACK=1", "NO_COLOR=1", "CF_NO_OSC_PROGRESS=1", "CI=1"}
	return cmd
}

type limitedCFOutput struct{ bytes.Buffer }

func (b *limitedCFOutput) Write(p []byte) (int, error) {
	if b.Len()+len(p) > 1<<20 {
		return 0, errors.New("Cloudflare output too large")
	}
	return b.Buffer.Write(p)
}

func cfRun(ctx context.Context, dir string, args ...string) ([]byte, error) {
	cloudflareMu.Lock()
	defer cloudflareMu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	cmd := cfCommand(ctx, dir, args...)
	var out limitedCFOutput
	cmd.Stdout = &out
	// CLI failures can contain account details or signed requests.
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, errors.New("Cloudflare 请求超时或已取消")
		}
		return nil, errors.New("Cloudflare 授权或 DNS 操作失败，请检查网络，或在 nh → e → 6 中重新授权")
	}
	return out.Bytes(), nil
}

type cloudflareDeviceProvider struct {
	host, dir string
	run       func(context.Context, string, ...string) ([]byte, error)
}

type cfDeviceZone struct{ ID, Name string }
type cfDeviceRecord struct {
	ID, Type, Name, Content string
	TTL                     int
}

func newCloudflareDeviceProvider(host, dir string) (*cloudflareDeviceProvider, error) {
	if !dnsName.MatchString(host) {
		return nil, errors.New("Cloudflare 浏览器授权需要有效域名")
	}
	for _, name := range []string{cloudflareNode, cloudflareCLI} {
		info, err := os.Stat(name)
		if err != nil || !info.Mode().IsRegular() {
			return nil, errors.New("当前镜像未包含 Cloudflare 官方 CLI，请使用浏览器授权版镜像")
		}
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || info.Mode().Perm()&0077 != 0 {
		return nil, errors.New("Cloudflare 授权目录必须仅所有者可访问")
	}
	return &cloudflareDeviceProvider{host: host, dir: dir, run: cfRun}, nil
}

func (p *cloudflareDeviceProvider) zone(ctx context.Context, zone string) (string, error) {
	zone = strings.TrimSuffix(zone, ".")
	if zone != p.host && !strings.HasSuffix(p.host, "."+zone) {
		return "", errors.New("拒绝访问目标域名以外的区域")
	}
	raw, err := p.run(ctx, p.dir, "zones", "list", "--name", zone, "--per-page", "50")
	if err != nil {
		return "", err
	}
	var zones []cfDeviceZone
	if json.Unmarshal(raw, &zones) != nil {
		return "", errors.New("Cloudflare 区域响应格式错误")
	}
	if len(zones) == 0 {
		return "", os.ErrNotExist
	}
	if len(zones) != 1 || zones[0].Name != zone || !cloudflareID.MatchString(zones[0].ID) {
		return "", errors.New("Cloudflare 区域不匹配")
	}
	return zones[0].ID, nil
}

func (p *cloudflareDeviceProvider) check(ctx context.Context) error {
	for zone := p.host; strings.Contains(zone, "."); zone = zone[strings.IndexByte(zone, '.')+1:] {
		_, err := p.zone(ctx, zone)
		if err == nil {
			return nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return errors.New("授权账号中未找到此域名所属区域，请使用管理该域名的账号重新授权")
}

func (p *cloudflareDeviceProvider) allowed(zone string, rec libdns.Record) (libdns.RR, error) {
	rr := rec.RR()
	if rr.Type != "TXT" || strings.TrimSuffix(libdns.AbsoluteName(rr.Name, zone), ".") != "_acme-challenge."+p.host || rr.Data == "" {
		return libdns.RR{}, errors.New("Cloudflare 自动授权仅用于目标域名的 ACME TXT 记录")
	}
	return rr, nil
}
func (p *cloudflareDeviceProvider) AppendRecords(ctx context.Context, zone string, records []libdns.Record) ([]libdns.Record, error) {
	for _, rec := range records {
		if _, err := p.allowed(zone, rec); err != nil {
			return nil, err
		}
	}
	id, err := p.zone(ctx, zone)
	if err != nil {
		return nil, err
	}
	var added []libdns.Record
	for _, rec := range records {
		rr, _ := p.allowed(zone, rec)
		ttl := max(60, int(rr.TTL/time.Second))
		body, _ := json.Marshal(map[string]any{"type": "TXT", "name": "_acme-challenge." + p.host, "content": rr.Data, "ttl": ttl})
		raw, err := p.run(ctx, p.dir, "dns", "records", "create", "--zone", id, "--body", string(body))
		if err != nil {
			return added, err
		}
		var created cfDeviceRecord
		if json.Unmarshal(raw, &created) != nil || !cloudflareID.MatchString(created.ID) || created.Type != "TXT" || created.Name != "_acme-challenge."+p.host {
			return added, errors.New("Cloudflare 新增记录响应不匹配")
		}
		added = append(added, rec)
	}
	return added, nil
}
func (p *cloudflareDeviceProvider) DeleteRecords(ctx context.Context, zone string, records []libdns.Record) ([]libdns.Record, error) {
	for _, rec := range records {
		if _, err := p.allowed(zone, rec); err != nil {
			return nil, err
		}
	}
	id, err := p.zone(ctx, zone)
	if err != nil {
		return nil, err
	}
	var deleted []libdns.Record
	for _, rec := range records {
		rr, _ := p.allowed(zone, rec)
		raw, err := p.run(ctx, p.dir, "dns", "records", "list", "--zone", id, "--type", "TXT", "--name", "_acme-challenge."+p.host, "--per-page", "100")
		if err != nil {
			return deleted, err
		}
		var matches []cfDeviceRecord
		if json.Unmarshal(raw, &matches) != nil {
			return deleted, errors.New("Cloudflare TXT 响应格式错误")
		}
		if len(matches) >= 100 {
			return deleted, errors.New("证书 TXT 记录过多，请先清理旧验证记录")
		}
		for _, item := range matches {
			value := item.Content
			if strings.HasPrefix(value, "\"") {
				if unquoted, e := strconv.Unquote(value); e == nil {
					value = unquoted
				}
			}
			if item.Type == "TXT" && item.Name == "_acme-challenge."+p.host && value == rr.Data && cloudflareID.MatchString(item.ID) {
				if _, err := p.run(ctx, p.dir, "dns", "records", "delete", item.ID, "--zone", id, "--force"); err != nil {
					return deleted, err
				}
			}
		}
		deleted = append(deleted, rec)
	}
	return deleted, nil
}

// The official CLI displays the verification URL and code separately with
// --no-browser. Add its documented user_code parameter for a clickable link.
type cfLoginOutput struct {
	mu                   sync.Mutex
	dest                 io.Writer
	pending              string
	verification         *url.URL
	expectCode, rendered bool
}

var cfUserCode = regexp.MustCompile("^[A-Za-z0-9-]{4,64}$")

func (w *cfLoginOutput) Write(data []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n, err := w.dest.Write(data)
	if err != nil {
		return n, err
	}
	w.pending += string(data)
	if len(w.pending) > 32768 {
		w.pending = ""
		return n, nil
	}
	for {
		line, rest, ok := strings.Cut(w.pending, "\n")
		if !ok {
			break
		}
		w.pending = rest
		line = strings.TrimSpace(line)
		if u, e := url.Parse(line); e == nil && u.Scheme == "https" && u.Host == "dash.cloudflare.com" && u.User == nil && strings.HasPrefix(u.Path, "/oauth2/device") {
			w.verification = u
		}
		if line == "and enter the code:" {
			w.expectCode = true
			continue
		}
		if w.expectCode && line != "" {
			if !w.rendered && w.verification != nil && cfUserCode.MatchString(line) {
				u := *w.verification
				q := u.Query()
				q.Set("user_code", line)
				u.RawQuery = q.Encode()
				fmt.Fprintf(w.dest, "\n直接打开此链接，验证码已填入，核对后登录并确认授权即可\n%s\n\n", u.String())
				w.rendered = true
			}
			w.expectCode = false
		}
	}
	return n, nil
}

func cloudflareLogin(ctx context.Context, host string) error {
	p, err := newCloudflareDeviceProvider(host, "/tls/oauth")
	if err != nil {
		return err
	}
	cloudflareMu.Lock()
	cmd := cfCommand(ctx, p.dir, "auth", "login", "--device", "--no-browser", "--no-use-keyring", "--scopes", "zone:read", "dns_records:edit")
	output := &cfLoginOutput{dest: os.Stderr}
	cmd.Stdout = output
	cmd.Stderr = output
	err = cmd.Run()
	cloudflareMu.Unlock()
	if err != nil {
		return errors.New("Cloudflare 授权未完成，原服务保持不变。可重试浏览器授权或选择令牌方式")
	}
	if err = p.check(ctx); err != nil {
		return err
	}
	fmt.Println("Cloudflare 授权已保存，后续续期和升级自动沿用，无需复制令牌。")
	return nil
}
