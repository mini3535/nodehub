package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testCertificate(t *testing.T, name string, from, to time.Time, usage x509.ExtKeyUsage) (string, string) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name}, DNSNames: []string{name}, NotBefore: from, NotAfter: to, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{usage}}
	if ip := net.ParseIP(name); ip != nil {
		cert.DNSNames = nil
		cert.IPAddresses = []net.IP{ip}
	}
	raw, err := x509.CreateCertificate(rand.Reader, cert, cert, pub, priv)
	if err != nil {
		t.Fatal(err)
	}
	key, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	c, k := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	if err := os.WriteFile(c, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: raw}), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(k, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key}), 0600); err != nil {
		t.Fatal(err)
	}
	return c, k
}

func TestTLSListenerAndHealth(t *testing.T) {
	now := time.Now()
	for _, name := range []string{"panel.example.test", "192.0.2.10"} {
		t.Run(name, func(t *testing.T) {
			c, k := testCertificate(t, name, now.Add(-time.Hour), now.Add(time.Hour), x509.ExtKeyUsageServerAuth)
			server, client, err := loadServerTLS(c, k, name)
			if err != nil {
				t.Fatal(err)
			}
			s := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/healthz" {
					t.Errorf("unexpected path %s", r.URL.Path)
				}
				w.Header().Set("X-NodeHub-Version", "test")
				w.WriteHeader(200)
			}))
			s.TLS = server
			s.StartTLS()
			defer s.Close()
			if err := checkLocalHealth(s.Listener.Addr().String(), client); err != nil {
				t.Fatal(err)
			}
			wrong := client.Clone()
			wrong.ServerName = "other.example.test"
			if err := checkLocalHealth(s.Listener.Addr().String(), wrong); err == nil {
				t.Fatal("wrong certificate name accepted")
			}
		})
	}
}

func TestTLSRejectsInvalidConfiguration(t *testing.T) {
	now := time.Now()
	c, k := testCertificate(t, "panel.example.test", now.Add(-time.Hour), now.Add(time.Hour), x509.ExtKeyUsageServerAuth)
	_, other := testCertificate(t, "panel.example.test", now.Add(-time.Hour), now.Add(time.Hour), x509.ExtKeyUsageServerAuth)
	for _, args := range [][3]string{{c, "", "panel.example.test"}, {"", k, "panel.example.test"}, {c, k, ""}, {c, k, "other.example.test"}, {c, other, "panel.example.test"}, {"missing", k, "panel.example.test"}} {
		if _, _, err := loadServerTLS(args[0], args[1], args[2]); err == nil {
			t.Errorf("invalid TLS configuration accepted %v", args)
		}
	}
	for _, value := range []struct {
		from, to time.Time
		usage    x509.ExtKeyUsage
	}{{now.Add(-2 * time.Hour), now.Add(-time.Hour), x509.ExtKeyUsageServerAuth}, {now.Add(time.Hour), now.Add(2 * time.Hour), x509.ExtKeyUsageServerAuth}, {now.Add(-time.Hour), now.Add(time.Hour), x509.ExtKeyUsageClientAuth}} {
		c, k := testCertificate(t, "panel.example.test", value.from, value.to, value.usage)
		if _, _, err := loadServerTLS(c, k, "panel.example.test"); err == nil {
			t.Fatal("invalid certificate accepted")
		}
	}
	if a, b, err := loadServerTLS("", "", ""); err != nil || a != nil || b != nil {
		t.Fatal("plain HTTP configuration changed")
	}
}

func TestHealthRejectsWrongSite(t *testing.T) {
	for _, status := range []int{200, 302, 503} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status) }))
		err := checkLocalHealth(strings.TrimPrefix(s.URL, "http://"), nil)
		s.Close()
		if err == nil {
			t.Fatalf("site with status %d accepted", status)
		}
	}
}

func TestCertificatePreparationRejectsLinks(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "original")
	if err := os.WriteFile(target, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, "cert.pem")); err != nil {
		t.Fatal(err)
	}
	if err := prepareServerTLS(filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")); err == nil {
		t.Fatal("symbolic link accepted")
	}
	if err := prepareServerTLS(target, filepath.Join(dir, "key.pem")); err == nil {
		t.Fatal("nonstandard filename accepted")
	}
	if raw, err := os.ReadFile(target); err != nil || string(raw) != "keep" {
		t.Fatal("source file changed")
	}
}
