package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/caddyserver/certmagic"
	"github.com/libdns/cloudflare"
	"github.com/miekg/dns"
)

func testListener(t *testing.T, m *certificateManager, addr string) {
	t.Helper()
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	m.addr = ln.Addr().String()
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-NodeHub-Version", "test")
		w.WriteHeader(200)
	})}
	go srv.Serve(tls.NewListener(ln, m.serverTLS()))
	t.Cleanup(func() { srv.Close() })
}

func TestCertificateRotation(t *testing.T) {
	now := time.Now()
	name := "panel.example.test"
	newPair := func() (string, string) {
		return testCertificate(t, name, now.Add(-time.Hour), now.Add(time.Hour), x509.ExtKeyUsageServerAuth)
	}
	c, k := newPair()
	m := &certificateManager{dir: t.TempDir(), host: name, certFile: c, keyFile: k}
	if err := m.start(); err != nil {
		t.Fatal(err)
	}
	testListener(t, m, "127.0.0.1:0")
	first := m.active.Load()
	c2, k2 := newPair()
	m.keyFile = k2
	if err := m.refresh(t.Context(), false); err == nil || first != m.active.Load() {
		t.Fatal("accepted partial replacement")
	}
	if err := checkLocalHealth(m.addr, pinnedClient(name, first.Leaf)); err != nil {
		t.Fatal(err)
	}
	m.certFile = c2
	addr := m.addr
	m.addr = "127.0.0.1:0"
	if err := m.refresh(t.Context(), false); err == nil || first != m.active.Load() {
		t.Fatal("failed self-check did not roll back")
	}
	m.addr = addr
	if err := m.refresh(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	cert, err := m.current()
	if err != nil || cert.Equal(first.Leaf) {
		t.Fatal("did not rotate")
	}
	if err := checkLocalHealth(addr, pinnedClient(name, cert)); err != nil {
		t.Fatal(err)
	}
	if err := m.command("force"); err == nil {
		t.Fatal("manual cert cannot issue")
	}
}

func TestDNSCredentials(t *testing.T) {
	m := &certificateManager{host: "panel.example.test", email: "admin@example.org", dnsFile: filepath.Join(t.TempDir(), "dns.env")}
	for _, method := range []string{"cloudflare", "alidns", "tencentcloud", "huaweicloud"} {
		m.method = method
		data := "ACCESS_KEY_ID=fixture\nACCESS_KEY_SECRET=dummy\n"
		if method == "cloudflare" {
			data = "API_TOKEN=dummy\n"
		}
		for _, bad := range []string{"", data + data, "EXTRA=0\n" + data, "API_TOKEN=bad value\n"} {
			if err := os.WriteFile(m.dnsFile, []byte(bad), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := m.issuer(); err == nil || strings.Contains(err.Error(), "dummy") {
				t.Fatal("unsafe credentials accepted or exposed")
			}
		}
		if err := os.WriteFile(m.dnsFile, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		iss, err := m.issuer()
		if err != nil || iss.DNS01Solver == nil || !iss.DisableTLSALPNChallenge || !iss.DisableHTTPChallenge {
			t.Fatal(method, err)
		}
	}
	os.Chmod(m.dnsFile, 0644)
	if _, err := m.issuer(); err == nil {
		t.Fatal("world readable credentials accepted")
	}
	m.method = "http"
	for _, bad := range []string{"*.example.org", "localhost", "192.0.2.1", "example.org/", "x..org"} {
		m.host = bad
		if _, err := m.issuer(); err == nil {
			t.Fatal(bad)
		}
	}
}

// The provider uses its normal API code, backed by an in-process zone.
// Both the ACME validator and the propagation check must see the TXT record.
type fixtureZone struct {
	sync.Mutex
	record  map[string]any
	updates int
}

func (z *fixtureZone) Do(req *http.Request) (*http.Response, error) {
	z.Lock()
	defer z.Unlock()
	if req.Host != "api.cloudflare.com" || req.Header.Get("Authorization") != "Bearer local-test" {
		return nil, fmt.Errorf("unexpected provider endpoint")
	}
	var result any
	switch {
	case req.Method == "GET" && strings.HasSuffix(req.URL.Path, "/zones"):
		result = []map[string]string{{"id": "test-zone", "name": "example.test"}}
	case req.Method == "POST" && strings.HasSuffix(req.URL.Path, "/test-zone/dns_records"):
		if err := json.NewDecoder(req.Body).Decode(&z.record); err != nil {
			return nil, err
		}
		if z.record["type"] != "TXT" || z.record["name"] != "_acme-challenge.dns" {
			return nil, fmt.Errorf("wrong TXT record")
		}
		z.record["name"] = "_acme-challenge.dns.example.test"
		z.record["id"] = "test-rr"
		z.record["ttl"] = 60
		result = z.record
		z.updates++
	case req.Method == "GET" && strings.HasSuffix(req.URL.Path, "/test-zone/dns_records"):
		result = []any{z.record}
	case req.Method == "DELETE" && strings.HasSuffix(req.URL.Path, "/test-zone/dns_records/test-rr"):
		result = z.record
		z.record = nil
	default:
		return nil, fmt.Errorf("unexpected DNS operation")
	}
	raw, _ := json.Marshal(map[string]any{"result": result, "success": true})
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(raw)))}, nil
}
func (z *fixtureZone) cli(_ context.Context, _ string, args ...string) ([]byte, error) {
	z.Lock()
	defer z.Unlock()
	const zid = "11111111111111111111111111111111"
	const rid = "22222222222222222222222222222222"
	switch strings.Join(args[:min(3, len(args))], " ") {
	case "zones list --name":
		return json.Marshal([]map[string]string{{"id": zid, "name": "example.test"}})
	case "dns records create":
		if err := json.Unmarshal([]byte(args[len(args)-1]), &z.record); err != nil {
			return nil, err
		}
		if z.record["type"] != "TXT" || z.record["name"] != "_acme-challenge.dns.example.test" {
			return nil, errors.New("wrong browser TXT")
		}
		z.record["id"] = rid
		z.updates++
		return json.Marshal(z.record)
	case "dns records list":
		if z.record == nil {
			return []byte("[]"), nil
		}
		return json.Marshal([]any{z.record})
	default:
		if strings.Join(args, " ") != "dns records delete "+rid+" --zone "+zid+" --force" {
			return nil, errors.New("unexpected browser DNS operation")
		}
		z.record = nil
		return json.Marshal(map[string]string{"id": rid})
	}
}

func (z *fixtureZone) txt() string {
	z.Lock()
	defer z.Unlock()
	value, _ := z.record["content"].(string)
	return strings.Trim(value, "\"")
}

// Opt-in, fully local ACME integration. Pebble must validate real challenges.
func TestPebble(t *testing.T) {
	binary := os.Getenv("NODEHUB_PEBBLE")
	if binary == "" {
		t.Skip("set NODEHUB_PEBBLE and PEBBLE_ROOT to run local CA tests")
	}
	dir := os.Getenv("PEBBLE_ROOT")
	packet, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	zone := new(fixtureZone)
	handler := dns.HandlerFunc(func(w dns.ResponseWriter, r *dns.Msg) {
		msg := new(dns.Msg)
		msg.SetReply(r)
		msg.Authoritative = true
		for _, q := range r.Question {
			if q.Qtype == dns.TypeSOA && q.Name == "example.test." {
				msg.Answer = append(msg.Answer, &dns.SOA{Hdr: dns.RR_Header{Name: q.Name, Rrtype: dns.TypeSOA, Class: dns.ClassINET, Ttl: 1}, Ns: "ns.example.test.", Mbox: "test.example.test.", Serial: 1, Refresh: 60, Retry: 60, Expire: 3600, Minttl: 1})
			}
			if q.Qtype == dns.TypeTXT && q.Name == "_acme-challenge.dns.example.test." {
				if txt := zone.txt(); txt != "" {
					msg.Answer = append(msg.Answer, &dns.TXT{Hdr: dns.RR_Header{Name: q.Name, Rrtype: dns.TypeTXT, Class: dns.ClassINET, Ttl: 1}, Txt: []string{txt}})
				}
			}
			if q.Qtype == dns.TypeA {
				msg.Answer = append(msg.Answer, &dns.A{Hdr: dns.RR_Header{Name: q.Name, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 1}, A: net.IPv4(127, 0, 0, 1)})
			}
		}
		w.WriteMsg(msg)
	})
	udp, err := net.ListenPacket("udp", packet.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	propagation := &dns.Server{PacketConn: udp, Handler: handler}
	go propagation.ActivateAndServe()
	defer propagation.Shutdown()
	server := &dns.Server{Listener: packet, Handler: handler}
	go server.ActivateAndServe()
	defer server.Shutdown()
	cfg, _ := json.Marshal(map[string]any{"pebble": map[string]any{"listenAddress": "127.0.0.1:14000", "managementListenAddress": "127.0.0.1:15000", "certificate": "test/certs/localhost/cert.pem", "privateKey": "test/certs/localhost/key.pem", "httpPort": 9080, "tlsPort": 9443, "keyAlgorithm": "ecdsa"}})
	file := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(file, cfg, 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(binary, "-config", file, "-dnsserver", packet.Addr().String())
	cmd.Dir = dir
	cmd.Env = []string{"PEBBLE_VA_NOSLEEP=1", "PEBBLE_WFE_NONCEREJECT=0", "PEBBLE_AUTHZREUSE=0"}
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	roots := x509.NewCertPool()
	ca, err := os.ReadFile(filepath.Join(dir, "test/certs/pebble.minica.pem"))
	if err != nil || !roots.AppendCertsFromPEM(ca) {
		t.Fatal(err)
	}
	client := http.Client{Timeout: time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}}}
	var res *http.Response
	for i := 0; i < 60; i++ {
		res, err = client.Get("https://localhost:15000/roots/0")
		if err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	ca, err = io.ReadAll(res.Body)
	res.Body.Close()
	if err != nil || !roots.AppendCertsFromPEM(ca) {
		t.Fatal("test root missing", err)
	}
	for _, scenario := range []string{"dns", "dns-browser"} {
		t.Run(scenario, func(t *testing.T) {
			zone.Lock()
			zone.record = nil
			zone.updates = 0
			zone.Unlock()
			m := &certificateManager{dir: t.TempDir(), host: "dns.example.test", email: "admin@nodehub.test", ca: "https://localhost:14000/dir", roots: roots, method: "cloudflare"}
			m.dnsFile = m.file("dns.env")
			if err := os.WriteFile(m.dnsFile, []byte("API_TOKEN=local-test"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := m.start(); err != nil {
				t.Fatal(err)
			}
			testListener(t, m, "127.0.0.1:0")
			template, err := m.issuer()
			if err != nil {
				t.Fatal(err)
			}
			solver := template.DNS01Solver.(*certmagic.DNS01Solver)
			solver.Resolvers = []string{packet.Addr().String()}
			solver.PropagationTimeout = 5 * time.Second
			solver.DNSProvider.(*cloudflare.Provider).HTTPClient = zone
			if scenario == "dns-browser" {
				solver.DNSProvider = &cloudflareDeviceProvider{host: m.host, run: zone.cli}
			}
			for _, force := range []bool{false, true} {
				raw, err := m.obtainWithIssuer(t.Context(), force, template)
				if err != nil {
					t.Fatal(err)
				}
				pair, err := verifiedPair(raw, m.host, roots)
				if err != nil {
					t.Fatal(err)
				}
				if err := m.activate(pair, raw); err != nil {
					t.Fatal(err)
				}
				if zone.txt() != "" {
					t.Fatal("challenge TXT was not removed")
				}
			}
			if zone.updates != 2 {
				t.Fatal("missing DNS validation")
			}
		})
	}
	for _, scenario := range []string{"http", "tls", "shared"} {
		t.Run(scenario, func(t *testing.T) {
			method := scenario
			addr := "127.0.0.1:0"
			if scenario == "shared" {
				method = "tls"
				addr = "127.0.0.1:9443"
			}
			m := &certificateManager{dir: t.TempDir(), host: scenario + ".example.test", email: "admin@nodehub.test", ca: "https://localhost:14000/dir", roots: roots, method: method, listenHost: "127.0.0.1"}
			if err := m.start(); err != nil {
				t.Fatal(err)
			}
			testListener(t, m, addr)
			ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
			defer cancel()
			if err := m.refresh(ctx, false); err != nil {
				t.Fatal(err)
			}
			first := m.active.Load()
			if err := m.refresh(ctx, false); err != nil || first != m.active.Load() {
				t.Fatal("unnecessary reissue", err)
			}
			if scenario == "http" {
				// The CA asks for early renewal. Expire only the local ARI
				// poll timestamp to avoid a six-hour wait in this test.
				window, _ := json.Marshal(map[string]any{"suggestedWindow": map[string]time.Time{"start": time.Now().Add(-time.Hour), "end": time.Now().Add(-time.Minute)}})
				payload, _ := json.Marshal(map[string]string{"Certificate": string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: first.Leaf.Raw})), "ARIResponse": string(window)})
				resp, err := client.Post("https://localhost:15000/set-renewal-info/", "application/json", strings.NewReader(string(payload)))
				if err != nil {
					t.Fatal(err)
				}
				resp.Body.Close()
				if resp.StatusCode != 200 {
					t.Fatal(resp.StatusCode)
				}
				files, _ := filepath.Glob(m.file("acme/certificates/*/*/*.json"))
				if len(files) != 1 {
					t.Fatalf("expected one metadata file, got %d", len(files))
				}
				data, err := os.ReadFile(files[0])
				if err != nil {
					t.Fatal(err)
				}
				stamp := regexp.MustCompile("\"_retryAfter\"[[:space:]]*:[[:space:]]*\"[^\"]+\"")
				if !stamp.Match(data) {
					t.Fatal("missing ARI retry timestamp")
				}
				if err := os.WriteFile(files[0], stamp.ReplaceAll(data, []byte("\"_retryAfter\":\"2000-01-01T00:00:00Z\"")), 0600); err != nil {
					t.Fatal(err)
				}
				if err := m.refresh(ctx, false); err != nil || first == m.active.Load() {
					t.Fatal("CA-requested automatic renewal failed", err)
				}
				first = m.active.Load()
			}
			if err := m.refresh(ctx, true); err != nil || first == m.active.Load() {
				t.Fatal("forced renewal failed", err)
			}
			if err := checkLocalHealth(m.addr, &tls.Config{RootCAs: roots, ServerName: m.host}); err != nil {
				t.Fatal(err)
			}
			if scenario == "shared" {
				// Interrupt the CA after a successful renewal. A failed attempt
				// must not disturb the listener or the pair used after restart.
				if err := cmd.Process.Kill(); err != nil {
					t.Fatal(err)
				}
				cmd.Wait()
				active := m.active.Load()
				if err := m.refresh(ctx, true); err == nil || active != m.active.Load() {
					t.Fatal("unexpected certificate change during CA outage", err)
				}
				if err := checkLocalHealth(m.addr, pinnedClient(m.host, active.Leaf)); err != nil {
					t.Fatal(err)
				}
			}
			again := &certificateManager{dir: m.dir, host: m.host, email: m.email, roots: roots, method: method, ca: m.ca}
			if err := again.start(); err != nil || again.active.Load() == nil || !again.active.Load().Leaf.Equal(m.active.Load().Leaf) {
				t.Fatal("restart lost certificate", err)
			}
		})
	}
}

func TestExpiryCheck(t *testing.T) {
	now := time.Now()
	due := now.Add(6 * time.Hour)
	for _, offset := range []time.Duration{-time.Hour, 0, time.Minute, 12 * time.Hour} {
		deadline := now.Add(offset)
		pair := &tls.Certificate{Leaf: &x509.Certificate{NotAfter: deadline}}
		want := due
		if offset == time.Minute {
			want = deadline
		}
		if got := beforeExpiry(now, due, pair); !got.Equal(want) {
			t.Fatalf("expiry %v: got %v, want %v", offset, got, want)
		}
	}
	if got := beforeExpiry(now, due, nil); !got.Equal(due) {
		t.Fatal("missing certificate must retain backoff")
	}
}

func TestCertificateControls(t *testing.T) {
	m := &certificateManager{dir: t.TempDir(), host: "test.example.org", method: "tls"}
	if err := m.command("pause"); err != nil {
		t.Fatal(err)
	}
	if !m.exists("paused") || m.command("check") == nil {
		t.Fatal("pause not enforced")
	}
	if err := m.command("resume"); err != nil || m.exists("paused") || !m.exists("check") {
		t.Fatal("resume failed", err)
	}
	if err := m.command("force"); err != nil || !m.exists("force") {
		t.Fatal("manual renewal missing", err)
	}
	if err := m.command("unknown"); err == nil {
		t.Fatal("unsupported action accepted")
	}
	for _, unsafe := range []string{"http://example.org", "https://user:password@example.org", "https://example.org/#hook", "https://", "", strings.Repeat("x", 2049)} {
		if err := m.setWebhook(strings.NewReader(unsafe)); err == nil {
			t.Fatal("invalid webhook accepted")
		}
	}
	requests := make(chan string, 3)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		requests <- string(data)
		if r.URL.Path == "/hook" {
			http.Redirect(w, r, "/ignored", http.StatusTemporaryRedirect)
		}
	}))
	defer srv.Close()
	original := http.DefaultTransport
	http.DefaultTransport = srv.Client().Transport
	defer func() { http.DefaultTransport = original }()
	if err := m.setWebhook(strings.NewReader(srv.URL + "/hook?fixture=hidden")); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(m.file("webhook"))
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("webhook permissions", err)
	}
	m.notify(t.Context(), "check certificate")
	if len(requests) != 1 {
		t.Fatal("unexpected number of requests, redirect must not be followed")
	}
	var msg map[string]string
	if err := json.Unmarshal([]byte(<-requests), &msg); err != nil || len(msg) != 3 || msg["host"] != m.host || msg["service"] != "NodeHub" || msg["message"] != "check certificate" {
		t.Fatal("unexpected webhook body")
	}
	if err := m.setWebhook(strings.NewReader("off")); err != nil || m.exists("webhook") {
		t.Fatal("disable webhook", err)
	}
}
