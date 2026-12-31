package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net/mail"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/caddyserver/certmagic"
	"github.com/libdns/alidns"
	"github.com/libdns/cloudflare"
	"github.com/libdns/huaweicloud"
	"github.com/libdns/tencentcloud"
	"go.uber.org/zap"
)

const checkInterval = time.Hour

// DNS credentials never go through Compose environment variables or CLI arguments.
func dnsProvider(method, file string, hostname ...string) (certmagic.DNSProvider, error) {
	info, err := os.Lstat(file)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 4096 || info.Mode().Perm()&0077 != 0 {
		return nil, errors.New("DNS 凭据需要仅所有者可读的普通文件，最多 4 KiB")
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, errors.New("无法读取 DNS 凭据")
	}
	fields := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok || v == "" || strings.ContainsAny(v, " \t\r\x00") || fields[k] != "" {
			return nil, errors.New("DNS 凭据格式错误，使用不带引号的 KEY=value，每行一个字段")
		}
		fields[k] = v
	}
	if method == "cloudflare-device" && len(fields) == 1 && fields["BROWSER_AUTH"] == "1" {
		host := os.Getenv("TLS_HOSTNAME")
		if len(hostname) > 0 {
			host = hostname[0]
		}
		return newCloudflareDeviceProvider(host, filepath.Join(filepath.Dir(file), "oauth"))
	}
	id, key := fields["ACCESS_KEY_ID"], fields["ACCESS_KEY_SECRET"]
	if method == "cloudflare" && len(fields) == 1 && fields["API_TOKEN"] != "" {
		return &cloudflare.Provider{APIToken: fields["API_TOKEN"]}, nil
	}
	if len(fields) == 2 && id != "" && key != "" {
		switch method {
		case "alidns":
			return &alidns.Provider{CredentialInfo: alidns.CredentialInfo{AccessKeyID: id, AccessKeySecret: key}}, nil
		case "tencentcloud":
			return &tencentcloud.Provider{SecretId: id, SecretKey: key}, nil
		case "huaweicloud":
			return &huaweicloud.Provider{AccessKeyId: id, SecretAccessKey: key}, nil
		}
	}
	return nil, errors.New("Cloudflare 使用 API_TOKEN，阿里云、腾讯云和华为云使用 ACCESS_KEY_ID 和 ACCESS_KEY_SECRET")
}

func prepareDNS(method string) error {
	const path = "/tls/dns.env"
	if method == "cloudflare-device" {
		if err := os.Mkdir("/tls/oauth", 0700); err != nil {
			return errors.New("无法创建新的 Cloudflare 授权目录")
		}
		if err := os.Chown("/tls/oauth", 10001, 10001); err != nil {
			return err
		}
	}
	if _, err := dnsProvider(method, path); err != nil {
		return err
	}
	for _, p := range []string{path, "/tls"} {
		mode := os.FileMode(0400)
		if p == "/tls" {
			mode = 0700
		}
		if err := os.Chown(p, 10001, 10001); err != nil {
			return err
		}
		if err := os.Chmod(p, mode); err != nil {
			return err
		}
	}
	return nil
}

var dnsName = regexp.MustCompile("^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?[.])+[a-z]([a-z0-9-]{0,61}[a-z0-9])?$")

func (m *certificateManager) issuer() (certmagic.ACMEIssuer, error) {
	contact, err := mail.ParseAddress(m.email)
	if err != nil || contact.Address != m.email {
		return certmagic.ACMEIssuer{}, errors.New("自动 HTTPS 需要有效的联系邮箱")
	}
	if len(m.host) > 253 || !dnsName.MatchString(m.host) || !certmagic.SubjectQualifiesForPublicCert(m.host) {
		return certmagic.ACMEIssuer{}, errors.New("自动 HTTPS 只支持单个公网域名")
	}
	issuer := certmagic.ACMEIssuer{CA: m.ca, ListenHost: m.listenHost, TrustedRoots: m.roots, Email: m.email, Agreed: true, DisableHTTPChallenge: true, DisableTLSALPNChallenge: true, Logger: zap.NewNop()}
	switch m.method {
	case "http":
		issuer.DisableHTTPChallenge = false
		issuer.AltHTTPPort = 9080
	case "tls":
		issuer.DisableTLSALPNChallenge = false
		issuer.AltTLSALPNPort = 9443
	case "cloudflare", "cloudflare-device", "alidns", "tencentcloud", "huaweicloud":
		p, err := dnsProvider(m.method, m.dnsFile, m.host)
		if err != nil {
			return issuer, err
		}
		issuer.DNS01Solver = &certmagic.DNS01Solver{DNSManager: certmagic.DNSManager{DNSProvider: p, Logger: zap.NewNop(), PropagationTimeout: 3 * time.Minute}}
	default:
		return issuer, errors.New("不支持此 ACME 验证方式")
	}
	return issuer, nil
}

// One synchronous pass refreshes ARI and renews only when necessary. The
// staging store is separate from the last pair actually served to browsers.
func (m *certificateManager) obtain(ctx context.Context, force bool) ([]byte, error) {
	template, err := m.issuer()
	if err != nil {
		return nil, err
	}
	return m.obtainWithIssuer(ctx, force, template)
}
func (m *certificateManager) obtainWithIssuer(ctx context.Context, force bool, template certmagic.ACMEIssuer) ([]byte, error) {
	var err error
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	var cfg *certmagic.Config
	logger := zap.NewNop() // provider errors may contain signed requests
	cache := certmagic.NewCache(certmagic.CacheOptions{GetConfigForCert: func(certmagic.Certificate) (*certmagic.Config, error) { return cfg, nil }, RenewCheckInterval: checkInterval, Logger: logger})
	defer cache.Stop()
	storage := &certmagic.FileStorage{Path: filepath.Join(m.dir, "acme")}
	cfg = certmagic.New(cache, certmagic.Config{Storage: storage, Logger: logger, OCSP: certmagic.OCSPConfig{DisableStapling: true}})
	issuer := certmagic.NewACMEIssuer(cfg, template)
	cfg.Issuers = []certmagic.Issuer{issuer}
	if m.method == "tls" {
		m.challenge.Store(cfg)
		defer m.challenge.Store(nil)
	}
	key := issuer.IssuerKey()
	crt := certmagic.StorageKeys.SiteCert(key, m.host)
	if force && storage.Exists(ctx, crt) {
		err = cfg.RenewCertSync(ctx, m.host, true)
	} else {
		err = cfg.ManageSync(ctx, []string{m.host})
	}
	if err != nil {
		switch m.method {
		case "http":
			return nil, errors.New("HTTP-01 失败，请检查域名 A/AAAA、外网 TCP 80 直达和 CA 限额")
		case "tls":
			return nil, errors.New("TLS-ALPN-01 失败，请检查外网 TCP 443 直达、域名解析、CDN 和 CA 限额")
		default:
			return nil, errors.New("DNS-01 失败，请检查 DNS 授权、TXT 记录传播、网络和 CA 限额")
		}
	}
	chain, err := storage.Load(ctx, crt)
	if err != nil {
		return nil, err
	}
	priv, err := storage.Load(ctx, certmagic.StorageKeys.SitePrivateKey(key, m.host))
	if err != nil {
		return nil, err
	}
	return append(append(chain, '\n'), priv...), nil
}

func verifiedPair(raw []byte, host string, roots *x509.CertPool) (*tls.Certificate, error) {
	pair, err := tls.X509KeyPair(raw, raw)
	if err != nil {
		return nil, errors.New("证书和私钥不匹配")
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	for _, der := range pair.Certificate[1:] {
		cert, err := x509.ParseCertificate(der)
		if err != nil {
			return nil, err
		}
		pool.AddCert(cert)
	}
	if _, err = leaf.Verify(x509.VerifyOptions{DNSName: host, Roots: roots, Intermediates: pool}); err != nil {
		return nil, fmt.Errorf("新证书链、名称或有效期检查失败 %w", err)
	}
	pair.Leaf = leaf
	return &pair, nil
}
