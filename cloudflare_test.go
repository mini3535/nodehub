package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/libdns/libdns"
)

func TestCloudflareDeviceRecords(t *testing.T) {
	const zid = "11111111111111111111111111111111"
	const rid = "22222222222222222222222222222222"
	const host = "panel.example.org"
	var calls [][]string
	p := &cloudflareDeviceProvider{host: host, dir: t.TempDir()}
	p.run = func(ctx context.Context, dir string, args ...string) ([]byte, error) {
		calls = append(calls, args)
		key := strings.Join(args[:min(3, len(args))], " ")
		switch key {
		case "zones list --name":
			if args[3] != "example.org" {
				t.Fatalf("wrong zone %v", args)
			}
			return json.Marshal([]map[string]any{{"id": zid, "name": "example.org"}})
		case "dns records create":
			if len(args) != 7 || args[3] != "--zone" || args[4] != zid || args[5] != "--body" {
				t.Fatalf("bad create %v", args)
			}
			var body map[string]any
			if json.Unmarshal([]byte(args[6]), &body) != nil || body["name"] != "_acme-challenge."+host || body["content"] != "challenge" || body["ttl"] != float64(60) {
				t.Fatalf("bad TXT %v", body)
			}
			body["id"] = rid
			return json.Marshal(body)
		case "dns records list":
			return json.Marshal([]map[string]any{
				{"id": rid, "name": "_acme-challenge." + host, "type": "TXT", "content": "\"challenge\""},
				{"id": "33333333333333333333333333333333", "name": "_acme-challenge." + host, "type": "TXT", "content": "other-challenge"},
				{"id": "44444444444444444444444444444444", "name": "other.example.org", "type": "TXT", "content": "challenge"},
			})
		default:
			if strings.Join(args, " ") != "dns records delete "+rid+" --zone "+zid+" --force" {
				t.Fatalf("unexpected command %v", args)
			}
			return json.Marshal(map[string]string{"id": rid})
		}
	}
	rec := libdns.RR{Type: "TXT", Name: "_acme-challenge.panel", Data: "challenge", TTL: time.Second}
	got, err := p.AppendRecords(context.Background(), "example.org.", []libdns.Record{rec})
	if err != nil || len(got) != 1 {
		t.Fatal(got, err)
	}
	got, err = p.DeleteRecords(context.Background(), "example.org.", got)
	if err != nil || len(got) != 1 || len(calls) != 5 {
		t.Fatal(got, err, calls)
	}
}

func TestCloudflareDeviceRefusesUnrelatedRecords(t *testing.T) {
	p := &cloudflareDeviceProvider{host: "panel.example.org", run: func(context.Context, string, ...string) ([]byte, error) {
		t.Fatal("unexpected API call")
		return nil, nil
	}}
	for _, rec := range []libdns.Record{libdns.TXT{Name: "other", Text: "a"}, libdns.TXT{Name: "_acme-challenge.evil", Text: "a"}, libdns.Address{Name: "_acme-challenge.panel"}} {
		if _, err := p.AppendRecords(context.Background(), "example.org.", []libdns.Record{rec}); err == nil {
			t.Fatal("accepted", rec)
		}
		if _, err := p.DeleteRecords(context.Background(), "example.org.", []libdns.Record{rec}); err == nil {
			t.Fatal("accepted delete", rec)
		}
	}
	if _, err := p.zone(context.Background(), "evil.org."); err == nil {
		t.Fatal("unrelated zone accepted")
	}
}

func TestCloudflareDeviceFindZoneAndFailures(t *testing.T) {
	p := &cloudflareDeviceProvider{host: "panel.example.org"}
	calls := 0
	p.run = func(_ context.Context, _ string, args ...string) ([]byte, error) {
		calls++
		if args[3] == "panel.example.org" {
			return []byte("[]"), nil
		}
		return json.Marshal([]map[string]string{{"id": "11111111111111111111111111111111", "name": "example.org"}})
	}
	if err := p.check(context.Background()); err != nil || calls != 2 {
		t.Fatal(err, calls)
	}
	p.run = func(context.Context, string, ...string) ([]byte, error) { return []byte("[]"), nil }
	if err := p.check(context.Background()); err == nil {
		t.Fatal("missing zone accepted")
	}
	p.run = func(context.Context, string, ...string) ([]byte, error) { return nil, errors.New("revoked") }
	if err := p.check(context.Background()); err == nil {
		t.Fatal("revoked grant accepted")
	}
	p.run = func(context.Context, string, ...string) ([]byte, error) { return []byte("invalid response"), nil }
	if err := p.check(context.Background()); err == nil {
		t.Fatal("invalid output accepted")
	}
}

func TestCloudflareCommandIsolation(t *testing.T) {
	t.Setenv("CLOUDFLARE_API_TOKEN", "do-not-inherit")
	t.Setenv("NODE_OPTIONS", "--invalid")
	t.Setenv("DEBUG", "1")
	cmd := cfCommand(context.Background(), "/tls/oauth", "auth", "login", "--scopes", "zone:read", "dns_records:edit")
	for _, entry := range cmd.Env {
		if strings.HasPrefix(entry, "CLOUDFLARE_API_TOKEN=") || strings.HasPrefix(entry, "NODE_OPTIONS=") || strings.HasPrefix(entry, "DEBUG=") {
			t.Fatal("inherited sensitive environment")
		}
	}
	if cmd.Dir != "/tls/oauth" || cmd.Path != cloudflareNode || cmd.Args[1] != cloudflareCLI {
		t.Fatal(cmd)
	}
	b := &limitedCFOutput{}
	if _, err := b.Write(make([]byte, 1<<20)); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Write([]byte("x")); err == nil {
		t.Fatal("unbounded command output")
	}
	_, err := newCloudflareDeviceProvider("bad host", t.TempDir())
	if err == nil {
		t.Fatal("invalid host accepted")
	}
	file := t.TempDir() + "/dns.env"
	if err := os.WriteFile(file, []byte("BROWSER_AUTH=1\nAPI_TOKEN=extra\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := dnsProvider("cloudflare-device", file, "panel.example.org"); err == nil {
		t.Fatal("mixed credentials accepted")
	}
}

func TestCloudflareLoginPrefilledLink(t *testing.T) {
	var out bytes.Buffer
	w := &cfLoginOutput{dest: &out}
	// Deliberately split the URL and code across writes.
	for _, part := range []string{"To authorize cf, please visit:\nhttps://dash.cloudflare.", "com/oauth2/device/verify\nand enter the code:\n\nTEST-", "CODE\n"} {
		if _, err := w.Write([]byte(part)); err != nil {
			t.Fatal(err)
		}
	}
	if !strings.Contains(out.String(), "https://dash.cloudflare.com/oauth2/device/verify?user_code=TEST-CODE") || !w.rendered {
		t.Fatal(out.String())
	}
	for _, target := range []string{"https://evil.example/oauth2/device", "https://dash.cloudflare.com.evil.example/oauth2/device", "http://dash.cloudflare.com/oauth2/device", "https://user@dash.cloudflare.com/oauth2/device"} {
		out.Reset()
		w = &cfLoginOutput{dest: &out}
		w.Write([]byte(target + "\nand enter the code:\nTEST-CODE\n"))
		if w.rendered {
			t.Fatal("untrusted link rendered", target)
		}
	}
}
