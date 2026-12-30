package main

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// Public callers use their own trusted roots. Only the local readiness check
// trusts the configured leaf, while still checking its name and validity.
func loadServerTLS(certFile, keyFile, name string) (*tls.Config, *tls.Config, error) {
	if certFile == "" && keyFile == "" && name == "" {
		return nil, nil, nil
	}
	if certFile == "" || keyFile == "" || name == "" {
		return nil, nil, errors.New("独立 HTTPS 需要证书、私钥和证书对应的域名或 IP")
	}
	pair, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, nil, fmt.Errorf("无法读取匹配的 PEM 证书和私钥，私钥不能有密码保护 %w", err)
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return nil, nil, fmt.Errorf("证书内容无效 %w", err)
	}
	if err := leaf.VerifyHostname(name); err != nil {
		return nil, nil, fmt.Errorf("证书与访问地址不匹配 %w", err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(leaf)
	if _, err := leaf.Verify(x509.VerifyOptions{Roots: roots, DNSName: name, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}); err != nil {
		return nil, nil, fmt.Errorf("证书尚未生效、已过期或不适合 HTTPS 服务 %w", err)
	}
	pair.Leaf = leaf
	server := &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{pair}}
	client := &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots, ServerName: name}
	return server, client, nil
}

// Used in a temporary installer container with only a newly staged certificate
// directory mounted writable. Application data is never mounted here.
func prepareServerTLS(certFile, keyFile string) error {
	dir := filepath.Dir(certFile)
	if filepath.Base(certFile) != "cert.pem" || filepath.Base(keyFile) != "key.pem" || filepath.Dir(keyFile) != dir {
		return errors.New("证书准备仅接受同一目录的 cert.pem 和 key.pem")
	}
	for _, path := range []string{certFile, keyFile, dir} {
		info, err := os.Lstat(path)
		if err != nil || info.Mode()&os.ModeSymlink != 0 || (path == dir && !info.IsDir()) || (path != dir && !info.Mode().IsRegular()) {
			return errors.New("证书目录中只能使用普通文件，不能包含符号链接")
		}
	}
	for _, path := range []string{certFile, keyFile, dir} {
		if err := os.Chown(path, 10001, 10001); err != nil {
			return errors.New("无法为非 root 服务用户设置证书所有者")
		}
		mode := os.FileMode(0400)
		if path == dir {
			mode = 0700
		}
		if err := os.Chmod(path, mode); err != nil {
			return errors.New("无法设置证书文件权限")
		}
	}
	return nil
}

func checkLocalHealth(addr string, clientTLS *tls.Config) error {
	scheme := "http"
	if clientTLS != nil {
		scheme = "https"
	}
	client := http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{TLSClientConfig: clientTLS}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Get(scheme + "://" + addr + "/healthz")
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || res.Header.Get("X-NodeHub-Version") == "" {
		return errors.New("健康检查失败")
	}
	return nil
}
