package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	// Include trusted fallback roots for HTTPS imports in scratch images.
	_ "golang.org/x/crypto/x509roots/fallback"
	"nodehub/internal/panel"
	"nodehub/internal/probe"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
func run() error {
	addr := flag.String("addr", env("ADDR", env("PORT", "127.0.0.1:8787")), "监听地址（仅填端口时绑定本机）")
	dataDir := flag.String("data", env("DATA_DIR", "./data"), "持久化目录")
	publicURL := flag.String("public-url", env("PUBLIC_BASE_URL", ""), "首次启动时的公开订阅根地址")
	keyFile := flag.String("key-file", env("KEY_FILE", ""), "单独挂载的原主密钥文件")
	demo := flag.Bool("demo", false, "本机内存演示，退出后重置")
	secure := flag.Bool("secure-cookie", envBool("COOKIE_SECURE", false), "通过 HTTPS 访问时启用 Secure Cookie")
	tlsCert := flag.String("tls-cert", env("TLS_CERT_FILE", ""), "独立 HTTPS 的 PEM 完整证书链")
	tlsKey := flag.String("tls-key", env("TLS_KEY_FILE", ""), "独立 HTTPS 的 PEM 私钥")
	tlsName := flag.String("tls-name", env("TLS_HOSTNAME", ""), "独立 HTTPS 证书对应的域名或 IP")
	certAction := flag.String("cert-action", "", "查看证书或请求检查、续期、暂停和告警配置")
	prepareDNSFile := flag.String("prepare-dns", "", "安装器专用，检查 DNS 凭据并限制权限")
	loginCloudflare := flag.Bool("cloudflare-login", false, "安装器专用，打开 Cloudflare 官方设备授权并保存登录")
	checkDNSFile := flag.String("check-dns", "", "安装器专用，以服务用户检查挂载的 DNS 凭据")
	checkTLS := flag.Bool("check-tls", false, "检查证书、私钥、访问地址和有效期后退出")
	prepareTLS := flag.Bool("prepare-tls", false, "安装器专用，校验证书并设置容器服务用户权限")
	setup := flag.Bool("setup-key", envBool("REQUIRE_SETUP_KEY", false), "首次设置时要求输入数据目录中的 setup.key。监听非回环地址时强制启用")
	restore := flag.String("restore", "", "从 NodeHub 数据库备份恢复到新目录，然后退出")
	keep := flag.Bool("keep-links", false, "仅当确认备份后权限和密码未变更，恢复时才保留订阅用户状态和设备授权")
	health := flag.Bool("healthcheck", false, "检查本机正在运行的 NodeHub 进程并退出")
	showKey := flag.Bool("show-setup-key", false, "从本机数据目录读取尚未使用的初始化密钥")
	probeFile := flag.String("probe", "", "作为 Linux 探针运行，读取面板生成的 JSON 配置")
	version := flag.Bool("version", false, "打印当前版本")
	flag.Parse()
	if *version {
		fmt.Println("NodeHub", panel.Version)
		return nil
	}
	if flag.NArg() != 0 {
		return errors.New("参数无效，请用 -help 查看选项")
	}
	if *probeFile != "" {
		if flag.NFlag() != 1 {
			return errors.New("-probe 需单独使用")
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return probe.Run(ctx, *probeFile)
	}
	if *showKey {
		key, e := panel.SecretFile(filepath.Join(*dataDir, "setup.key"), false)
		if e != nil {
			return errors.New("未找到初始化密钥。请确认目录正确且尚未初始化")
		}
		fmt.Println(key)
		return nil
	}
	if *keep && *restore == "" {
		return errors.New("-keep-links 仅可在 -restore 时使用")
	}
	if *restore != "" {
		return panel.Restore(*restore, *keyFile, *dataDir, *keep)
	}
	if !strings.Contains(*addr, ":") {
		*addr = "127.0.0.1:" + *addr
	}
	host, port, err := net.SplitHostPort(*addr)
	if err != nil || port == "" {
		return errors.New("请使用 host:port 或端口号")
	}
	if *loginCloudflare {
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()
		ctx, timeout := context.WithTimeout(ctx, 6*time.Minute)
		defer timeout()
		return cloudflareLogin(ctx, *tlsName)
	}
	if *prepareDNSFile != "" {
		return prepareDNS(*prepareDNSFile)
	}
	if *checkDNSFile != "" {
		_, err := dnsProvider(*checkDNSFile, "/tls/dns.env")
		return err
	}
	method := env("ACME_METHOD", "")
	if method != "" && (*tlsCert != "" || *tlsKey != "" || *tlsName == "" || *demo || *checkTLS || *prepareTLS) {
		return errors.New("自动 HTTPS 需要域名，不能混用自备证书或演示模式")
	}
	if method == "" && (*tlsCert != "" || *tlsKey != "" || *tlsName != "") && (*tlsCert == "" || *tlsKey == "" || *tlsName == "") {
		return errors.New("独立 HTTPS 需要证书、私钥和访问地址")
	}
	if *checkTLS || *prepareTLS {
		serverTLS, _, err := loadServerTLS(*tlsCert, *tlsKey, *tlsName)
		if err != nil {
			return err
		}
		if serverTLS == nil {
			return errors.New("请指定证书、私钥和访问地址")
		}
		if *prepareTLS {
			if err := prepareServerTLS(*tlsCert, *tlsKey); err != nil {
				return err
			}
		}
		fmt.Println("HTTPS 证书、私钥、访问地址和有效期检查通过")
		return nil
	}
	localHost := host
	if host == "" || host == "0.0.0.0" {
		localHost = "127.0.0.1"
	} else if host == "::" {
		localHost = "::1"
	}
	m := &certificateManager{host: *tlsName, method: method, email: env("ACME_EMAIL", ""), dnsFile: "/tls/dns.env", certFile: *tlsCert, keyFile: *tlsKey, addr: net.JoinHostPort(localHost, port)}
	kind := "manual"
	if method != "" {
		kind = "automatic"
	}
	m.dir = filepath.Join(*dataDir, "https", fmt.Sprintf("%x", sha256.Sum256([]byte(kind+":"+m.host))))
	if *certAction != "" {
		if m.host == "" {
			return errors.New("请先配置独立 HTTPS")
		}
		return m.command(*certAction)
	}
	if *health {
		if !panel.IsLocal(localHost) {
			return errors.New("健康检查仅支持本机回环地址")
		}
		var clientTLS *tls.Config
		if m.host != "" {
			leaf, err := m.current()
			if err == nil {
				clientTLS = pinnedClient(m.host, leaf)
			} else if method == "" {
				// Preserve the standalone CLI health check when the caller
				// supplies the two PEM files but no data directory.
				_, clientTLS, err = loadServerTLS(*tlsCert, *tlsKey, *tlsName)
			}
			if err != nil {
				return err
			}
		}
		return checkLocalHealth(m.addr, clientTLS)
	}
	var serverTLS *tls.Config
	if m.host != "" {
		*secure = true
		if *demo {
			tmp, err := os.MkdirTemp("", "nodehub-tls-")
			if err != nil {
				return err
			}
			defer os.RemoveAll(tmp)
			m.dir = tmp
		}
	}
	if *demo && !panel.IsLocal(host) {
		return errors.New("演示模式仅允许本机地址")
	}
	root := strings.TrimRight(*publicURL, "/")
	if !panel.ValidPublicURL(root) {
		return errors.New("请使用有效 HTTPS 根地址")
	}
	requireKey := !panel.IsLocal(host) || *setup || *secure || root != ""
	opt := panel.Options{Dir: *dataDir, KeyFile: *keyFile, PublicURL: root, Secure: *secure, RemoteSetup: requireKey, Demo: *demo, Sample: sample}
	store, err := panel.NewStore(opt)
	if err != nil {
		return err
	}
	defer store.Close()
	// Only the owner of the data directory may change the active pin.
	if m.host != "" {
		if err := m.start(); err != nil {
			return err
		}
		serverTLS = m.serverTLS()
	}
	site, err := panel.NewSite(store, embeddedWeb())
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	srv := &http.Server{Handler: site, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 35 * time.Second, WriteTimeout: 35 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32 << 10}
	scheme := "http"
	if serverTLS != nil {
		scheme = "https"
		m.addr = net.JoinHostPort(localHost, strconv.Itoa(ln.Addr().(*net.TCPAddr).Port))
		ln = tls.NewListener(ln, serverTLS)
	}
	log.Printf("NodeHub v%s · %s://%s", panel.Version, scheme, ln.Addr())
	if *demo {
		log.Println("本机演示模式 · 请勿输入真实凭据，关闭后重置")
	} else if _, err := os.Stat(filepath.Join(*dataDir, "setup.key")); requireKey && err == nil {
		log.Printf("首次初始化请在服务器读取 %s", filepath.Join(*dataDir, "setup.key"))
	}
	if !panel.IsLocal(host) && !*secure {
		log.Print("请限制面板访问。对外提供服务时应配置 TLS 反向代理，并启用 COOKIE_SECURE。")
	}
	errs := make(chan error, 1)
	go func() { errs <- srv.Serve(ln) }()
	if serverTLS != nil {
		go m.run(ctx)
	}
	select {
	case err = <-errs:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	return srv.Shutdown(shutdown)
}
func env(k, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return fallback
}
func envBool(k string, fallback bool) bool {
	v := env(k, "")
	if v == "" {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		log.Fatalf("%s 必须为 true 或 false", k)
	}
	return b
}
