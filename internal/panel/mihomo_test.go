package panel

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// Exercise a real Mihomo profile with a loopback HTTP provider. No proxy
// listener, TUN, health checks, outbound requests or user profile are needed.
func TestMihomoProviderRefresh(t *testing.T) {
	core := os.Getenv("MIHOMO_BIN")
	if core == "" {
		t.Skip("set MIHOMO_BIN to run with an installed core")
	}
	raw, err := os.ReadFile("../../examples/nodes.yaml")
	if err != nil {
		t.Fatal(err)
	}
	st, err := NewStore(Options{Demo: true, Sample: raw})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	site, err := NewSite(st, fstest.MapFS{})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(site)
	defer server.Close()
	h := harness{t, st, server.Client(), server}
	token := h.action("devices/issue", Request{ID: "router", Name: "Core"}, 200)["token"].(string)
	tokenFull := h.action("devices/issue", Request{ID: "desktop", Name: "Desktop"}, 200)["token"].(string)
	config := fmt.Sprintf(`proxy-providers:
  nodehub:
    type: http
    proxy: DIRECT
    url: %q
    path: ./providers/nodehub.yaml
    interval: 43200
proxy-groups:
  - name: LocalSelection
    type: select
    use: [nodehub]
rules:
  - DOMAIN,local.example.invalid,DIRECT
  - MATCH,LocalSelection
`, server.URL+"/s/"+token)
	var all []string
	for _, n := range st.read().Nodes {
		all = append(all, n.Name)
	}
	t.Run("full", func(t *testing.T) {
		client := startCore(t, core, h.call("/s/"+tokenFull, nil, 200))
		checkGroup(t, client, "节点选择", all)
	})
	t.Run("provider", func(t *testing.T) {
		client := startCore(t, core, []byte(config))
		checkGroup(t, client, "LocalSelection", all[:6])
		h.action("nodes/batch", Request{IDs: []string{st.read().Nodes[6].ID}, Mode: "group", ID: "home"}, 200)
		h.action("subs/publish", Request{IDs: []string{"router"}}, 200)
		req, _ := http.NewRequest("PUT", "http://localhost/providers/proxies/nodehub", nil)
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode/100 != 2 {
			t.Fatal("provider refresh", res.Status)
		}
		checkGroup(t, client, "LocalSelection", all[:7])
		res, err = client.Get("http://localhost/rules")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out struct {
			Rules []struct{ Payload, Proxy string }
		}
		if err = json.NewDecoder(res.Body).Decode(&out); err != nil || len(out.Rules) != 2 || out.Rules[0].Payload != "local.example.invalid" || out.Rules[0].Proxy != "DIRECT" {
			t.Fatal("local rules not retained")
		}
	})
}

func startCore(t *testing.T, core string, config []byte) *http.Client {
	t.Helper()
	// Use a short, private path to stay below the macOS UNIX socket limit.
	dir, err := os.MkdirTemp("/tmp", "nh-core-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	sock := filepath.Join(dir, "api.sock")
	file := filepath.Join(dir, "config.yaml")
	if err = os.WriteFile(file, config, 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	cmd := exec.CommandContext(ctx, core, "-d", dir, "-f", file, "-ext-ctl-unix", sock)
	cmd.Dir = dir
	cmd.Env = []string{"HOME=" + dir, "TMPDIR=" + dir, "PATH=" + os.Getenv("PATH")}
	if err = cmd.Start(); err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); _ = cmd.Wait() })
	client := &http.Client{Timeout: 8 * time.Second, Transport: &http.Transport{DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", sock)
	}}}
	t.Cleanup(client.CloseIdleConnections)
	return client
}
func checkGroup(t *testing.T, client *http.Client, group string, want []string) {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	var got []string
	var err error
	for time.Now().Before(deadline) {
		var r *http.Response
		r, err = client.Get("http://localhost/proxies/" + url.PathEscape(group))
		if err == nil {
			var result struct{ All []string }
			err = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&result)
			r.Body.Close()
			got = result.All
			if err == nil && slices.Equal(got, want) {
				t.Logf("%s loaded %d members in order", group, len(got))
				return
			}
		}
		time.Sleep(60 * time.Millisecond)
	}
	t.Fatalf("%s actual %d, expected %d: %v", group, len(got), len(want), err)
}

// Load the exact bytes served by a device link, including the extended
// protocols in the converter, in a disposable client profile.
func TestMihomoConvertedDevice(t *testing.T) {
	core := os.Getenv("MIHOMO_BIN")
	if core == "" {
		t.Skip("set MIHOMO_BIN to run with an installed core")
	}
	h := setup(t, t.TempDir(), false)
	h.init()
	encoded := base64.RawStdEncoding.EncodeToString([]byte("none:12345678-1234-4234-9234-000000000345@router.example.invalid:1443"))
	data := strings.Join([]string{convertBeta, convertAlpha,
		"vless://" + encoded + "?remarks=Router%20A&tls=1&peer=cdn.example.invalid&udp=1&xtls=2&pbk=MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY&sid=0123abcdef&fingerprint=chrome",
		"ss://YWVzLTEyOC1nY206ZXhhbXBsZQ@relay.example.invalid:8443#SS-Sample",
		"hy2://placeholder@hy.invalid:8443?sni=hy.invalid#HY2-Sample",
		"tuic://12345678-1234-4234-9234-000000000123:placeholder@tuic.invalid:443?alpn=h3#TUIC-Sample",
		"vmess://12345678-1234-4234-9234-000000000123@vm.invalid:443?type=ws&path=%2Fsample&security=tls#VMess-Sample",
		"trojan://test-only@tr.invalid:443?type=grpc&serviceName=test#Trojan-Sample",
		"anytls://test-only@at.invalid:443?sni=at.invalid#AnyTLS-Sample"}, "\n")
	in := convertInput("full", data)
	ticket := h.action("convert/issue", in, 200)["token"].(string)
	client := startCore(t, core, h.call("/s/"+ticket, nil, 200))
	checkGroup(t, client, "节点选择", []string{"Beta", "Alpha", "Router A", "SS-Sample", "HY2-Sample", "TUIC-Sample", "VMess-Sample", "Trojan-Sample", "AnyTLS-Sample"})
}
