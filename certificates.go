package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/caddyserver/certmagic"
)

// Only the service process mutates the active pair. Administrative commands
// use private files in the volume, never a publicly reachable API.
type certificateManager struct {
	dir, host, method, email, dnsFile, certFile, keyFile, addr, listenHost string
	ca                                                                     string
	roots                                                                  *x509.CertPool
	active                                                                 atomic.Pointer[tls.Certificate]
	challenge                                                              atomic.Pointer[certmagic.Config]
}

func (m *certificateManager) file(name string) string { return filepath.Join(m.dir, name) }
func (m *certificateManager) exists(name string) bool {
	_, err := os.Stat(m.file(name))
	return err == nil
}
func (m *certificateManager) save(name string, data []byte) error {
	f, err := os.CreateTemp(m.dir, ".staged-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), m.file(name))
}
func (m *certificateManager) serverTLS() *tls.Config {
	return &tls.Config{MinVersion: tls.VersionTLS12, NextProtos: []string{"http/1.1", "acme-tls/1"}, GetCertificate: func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
		if len(hello.SupportedProtos) == 1 && hello.SupportedProtos[0] == "acme-tls/1" {
			if c := m.challenge.Load(); c != nil && strings.EqualFold(hello.ServerName, m.host) {
				return c.GetCertificate(hello)
			}
			return nil, errors.New("无待处理的域名验证")
		}
		pair := m.active.Load()
		if pair == nil || !time.Now().Before(pair.Leaf.NotAfter) {
			return nil, errors.New("尚无有效 HTTPS 证书")
		}
		return pair, nil
	}}
}
func pinnedClient(host string, leaf *x509.Certificate) *tls.Config {
	roots := x509.NewCertPool()
	roots.AddCert(leaf)
	return &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots, ServerName: host}
}
func (m *certificateManager) current() (*x509.Certificate, error) {
	der, err := os.ReadFile(m.file("active.der"))
	if err != nil {
		return nil, errors.New("尚未加载证书，请查看服务日志")
	}
	return x509.ParseCertificate(der)
}
func (m *certificateManager) start() error {
	if err := os.MkdirAll(m.dir, 0700); err != nil {
		return err
	}
	if m.method != "" {
		// A restart during a CA outage must still serve the previously verified pair.
		if raw, err := os.ReadFile(m.file("good.pem")); err == nil {
			if pair, err := verifiedPair(raw, m.host, m.roots); err == nil {
				m.active.Store(pair)
			}
		}
		if _, err := m.issuer(); err != nil && m.active.Load() == nil {
			return err
		}
	} else {
		cfg, _, err := loadServerTLS(m.certFile, m.keyFile, m.host)
		if err != nil {
			return err
		}
		m.active.Store(&cfg.Certificates[0])
	}
	if pair := m.active.Load(); pair != nil {
		return m.save("active.der", pair.Leaf.Raw)
	}
	// An expired cached pair must not appear as an active certificate.
	return m.remove("active.der")
}
func (m *certificateManager) refresh(ctx context.Context, force bool) error {
	var pair *tls.Certificate
	var raw []byte
	var err error
	if m.method != "" {
		raw, err = m.obtain(ctx, force)
		if err != nil {
			return err
		}
		pair, err = verifiedPair(raw, m.host, m.roots)
		if err != nil {
			return err
		}
	} else {
		cfg, _, err := loadServerTLS(m.certFile, m.keyFile, m.host)
		if err != nil {
			return errors.New("自备证书检查失败，请核对文件、域名和有效期")
		}
		pair = &cfg.Certificates[0]
	}
	return m.activate(pair, raw)
}
func (m *certificateManager) activate(pair *tls.Certificate, raw []byte) error {
	old := m.active.Load()
	if old != nil && slices.EqualFunc(old.Certificate, pair.Certificate, bytes.Equal) {
		return nil
	}
	m.active.Store(pair)
	// Check a new handshake and the actual service before committing to disk.
	err := checkLocalHealth(m.addr, pinnedClient(m.host, pair.Leaf))
	if err == nil {
		err = m.save("active.der", pair.Leaf.Raw)
	}
	if err == nil && m.method != "" {
		err = m.save("good.pem", raw)
	}
	if err != nil {
		m.active.Store(old)
		if old != nil {
			_ = m.save("active.der", old.Leaf.Raw)
		} else {
			_ = m.remove("active.der")
		}
		return errors.New("新证书 HTTPS 自检或持久化失败，已回退")
	}
	log.Printf("HTTPS 证书已生效，截止 %s", pair.Leaf.NotAfter.UTC().Format(time.RFC3339))
	return nil
}

// Never let the next retry or the daily warning skip the moment the
// certificate expires. After expiry keep the normal retry backoff.
func beforeExpiry(now, due time.Time, pair *tls.Certificate) time.Time {
	if pair != nil && now.Before(pair.Leaf.NotAfter) && pair.Leaf.NotAfter.Before(due) {
		return pair.Leaf.NotAfter
	}
	return due
}

func (m *certificateManager) run(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	var next, warnAt, alertAt time.Time
	failures := 0
	for {
		now := time.Now()
		pair := m.active.Load()
		paused := m.method != "" && m.exists("paused")
		if now.After(warnAt) {
			var warning string
			switch {
			case pair == nil && paused:
				warning = "没有有效证书，自动续期已暂停，请使用 nh --cert resume 恢复"
			case pair != nil && !now.Before(pair.Leaf.NotAfter):
				warning = "证书已过期，请立即检查续期状态"
			case pair != nil && pair.Leaf.NotAfter.Sub(now) < 14*24*time.Hour:
				warning = "证书将在 14 天内到期，请检查续期状态"
			}
			if warning != "" {
				m.notify(ctx, warning)
				warnAt = beforeExpiry(now, now.Add(24*time.Hour), pair)
			}
		}
		force := m.exists("force")
		check := m.exists("check")
		if force || check || now.After(next) {
			if force {
				_ = os.Remove(m.file("force"))
			}
			if check {
				_ = os.Remove(m.file("check"))
			}
			next = now.Add(checkInterval)
			if m.method == "" {
				next = now.Add(30 * time.Second)
			}
			if force || !paused {
				err := m.refresh(ctx, force)
				if ctx.Err() != nil {
					return
				}
				report := m.method != "" || err != nil || check || failures > 0 || pair != m.active.Load() || !m.exists("last")
				msg := "检查通过"
				if err != nil {
					failures++
					delay := min(time.Minute<<min(failures-1, 9), 6*time.Hour)
					if m.method == "" {
						delay = 30 * time.Second
					}
					next = time.Now().Add(delay)
					msg = fmt.Sprintf("连续失败 %d 次，%s 后重试。%v", failures, delay, err)
					log.Print("HTTPS ", msg)
					if (failures >= 3 || pair == nil || now.After(pair.Leaf.NotAfter)) && now.After(alertAt) {
						m.notify(ctx, "证书申请或加载失败，请检查日志")
						alertAt = now.Add(6 * time.Hour)
					}
				} else {
					if failures > 0 || force || check {
						log.Print("HTTPS 证书检查通过")
					}
					failures = 0
					alertAt = time.Time{}
					if pair != m.active.Load() {
						warnAt = time.Time{}
					}
				}
				if m.method == "" && err == nil && !check && !m.exists("last") {
					log.Print("HTTPS 证书热加载已启用")
				}
				if report {
					if err := m.save("last", []byte(time.Now().UTC().Format(time.RFC3339)+"  "+msg)); err != nil {
						log.Print("HTTPS 无法记录检查结果")
					}
				}
			}
			next = beforeExpiry(now, next, m.active.Load())
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
func (m *certificateManager) notify(ctx context.Context, message string) {
	log.Print("HTTPS 提醒  ", message)
	data, err := os.ReadFile(m.file("webhook"))
	if err != nil {
		return
	}
	payload, _ := json.Marshal(map[string]string{"service": "NodeHub", "host": m.host, "message": message})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, string(data), bytes.NewReader(payload))
	if err != nil || req.URL.Scheme != "https" {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err == nil {
		res.Body.Close()
		if res.StatusCode/100 == 2 {
			return
		}
	}
	log.Print("HTTPS 告警发送失败，请检查 Webhook")
}
func (m *certificateManager) command(action string) error {
	if m.method == "" && action != "status" && action != "check" && action != "webhook" {
		return errors.New("自备证书由原签发工具续期，NodeHub 自动热加载")
	}
	switch action {
	case "status":
		fmt.Println("域名或 IP  ", m.host, " · 热加载已开启")
		if m.method != "" {
			fmt.Println("验证方式  ", methodLabel(m.method), " · 自动续期  ", onOff(!m.exists("paused")))
		} else {
			fmt.Println("自备证书 · 原签发工具负责续期")
		}
		fmt.Println("Webhook  ", onOff(m.exists("webhook")))
		if last, err := os.ReadFile(m.file("last")); err == nil {
			fmt.Println("上次检查  ", string(last))
		}
		cert, err := m.current()
		if err != nil {
			return err
		}
		fmt.Printf("签发机构  %s\n到期时间  %s · 剩余 %.1f 天\n", cert.Issuer.CommonName, cert.NotAfter.UTC().Format(time.RFC3339), time.Until(cert.NotAfter).Hours()/24)
		if time.Until(cert.NotAfter) <= 0 {
			return errors.New("证书已过期")
		}
		if time.Until(cert.NotAfter) < 14*24*time.Hour {
			fmt.Println("提醒  证书将在 14 天内到期")
		}
		return nil
	case "webhook":
		return m.setWebhook(os.Stdin)
	case "pause":
		return m.save("paused", nil)
	case "resume":
		if err := m.remove("paused"); err != nil {
			return err
		}
		action = "check"
	case "force", "check":
		if action == "check" && m.exists("paused") {
			return errors.New("已暂停自动续期，请先恢复")
		}
	default:
		return errors.New("无此证书操作")
	}
	if err := m.save(action, nil); err != nil {
		return err
	}
	fmt.Println("已提交请求，请稍后查看证书状态与日志。")
	return nil
}
func (m *certificateManager) remove(name string) error {
	err := os.Remove(m.file(name))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
func onOff(on bool) string {
	if on {
		return "开启"
	}
	return "关闭"
}

func (m *certificateManager) setWebhook(in io.Reader) error {
	data, err := io.ReadAll(io.LimitReader(in, 2049))
	if err != nil || len(data) > 2048 {
		return errors.New("告警地址过长")
	}
	value := strings.TrimSpace(string(data))
	if value == "off" {
		return m.remove("webhook")
	}
	u, err := url.Parse(value)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return errors.New("需要有效的 HTTPS 告警地址")
	}
	return m.save("webhook", []byte(value))
}

func methodLabel(method string) string {
	labels := map[string]string{"http": "HTTP-01", "tls": "TLS-ALPN-01", "cloudflare": "Cloudflare DNS", "alidns": "阿里云 DNS", "tencentcloud": "腾讯云 DNSPod", "huaweicloud": "华为云 DNS"}
	return labels[method]
}
