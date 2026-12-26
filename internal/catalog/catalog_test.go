package catalog

import (
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func fixture(t *testing.T) []Node {
	t.Helper()
	raw, err := os.ReadFile("../../examples/nodes.yaml")
	if err != nil {
		t.Fatal(err)
	}
	rows, err := ParseImport(string(raw), nil)
	if err != nil {
		t.Fatal(err)
	}
	var nodes []Node
	counts := map[string]int{}
	for _, r := range rows {
		if r.Status != "ready" {
			t.Fatalf("line %d: %s", r.Line, r.Message)
		}
		r.Node.ID = ID()
		nodes = append(nodes, r.Node)
		counts[r.Type]++
	}
	if !reflect.DeepEqual(counts, map[string]int{"vless": 15, "ss": 7, "hysteria2": 3, "socks5": 2, "tuic": 1}) {
		t.Fatal(counts)
	}
	again, err := ParseImport(string(raw), nodes)
	if err != nil || len(again) != 28 {
		t.Fatal(err)
	}
	for _, r := range again {
		if r.Status != "duplicate" {
			t.Error(r)
		}
	}
	return nodes
}

func TestOutput(t *testing.T) {
	nodes := fixture(t)
	for _, mode := range []string{"select", "url-test", "fallback"} {
		p := Policy{ID: "a", Mode: mode, Default: "节点选择", Rules: []string{"DOMAIN-SUFFIX,example.org,DIRECT"}}
		for _, format := range []string{"full", "provider"} {
			sub := Subscription{Scope: "all", Format: format, PolicyID: "a"}
			snap, e := Build(sub, nodes, []Policy{p}, false)
			if e != nil {
				t.Fatal(e)
			}
			if len(snap.Members) != 28 {
				t.Fatal(len(snap.Members))
			}
			hidden, e := Build(sub, nodes, []Policy{p}, true)
			if e != nil || strings.Contains(hidden.Data, "example-only-") || strings.Contains(hidden.Data, "12345678-") {
				t.Fatal("unmasked secret")
			}
			rows, e := ParseImport(snap.Data, nodes)
			if e != nil || len(rows) != 28 {
				t.Fatal(e)
			}
			for _, r := range rows {
				if r.Status != "duplicate" {
					t.Fatal(r.Message)
				}
			}
			if format == "provider" {
				var fields map[string]any
				if yaml.Unmarshal([]byte(snap.Data), &fields) != nil || len(fields) != 1 {
					t.Fatal("provider must only contain proxies")
				}
			}
			if core := os.Getenv("MIHOMO_BIN"); core != "" {
				checkCore(t, core, snap)
			}
		}
	}
}
func checkCore(t *testing.T, core string, snap Snapshot) {
	t.Helper()
	dir := t.TempDir()
	config := snap.Data
	if snap.Format == "provider" {
		if err := os.WriteFile(filepath.Join(dir, "nodes.yaml"), []byte(config), 0600); err != nil {
			t.Fatal(err)
		}
		config = `proxy-providers:
  sample:
    type: file
    path: ./nodes.yaml
proxy-groups:
  - name: Example
    type: select
    use: [sample]
rules: ["MATCH,Example"]
`
	}
	file := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(file, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	if out, e := exec.Command(core, "-t", "-d", dir, "-f", file).CombinedOutput(); e != nil {
		t.Fatalf("mihomo %s: %v\n%s", snap.Format, e, out)
	}
}
func TestLinks(t *testing.T) {
	const uuid = "12345678-1234-4234-9234-000000000123"
	links := []string{
		"vless://" + uuid + "@one.example.invalid:443?security=tls&sni=one.example.invalid&type=ws&path=%2Fws&host=one.example.invalid#Alpha",
		"ss://" + base64.RawURLEncoding.EncodeToString([]byte("aes-128-gcm:example")) + "@two.example.invalid:1234#Beta",
		"hy2://example@three.example.invalid:1234?sni=three.example.invalid&alpn=h3#Gamma",
		"tuic://" + uuid + ":example@four.example.invalid:443?congestion_control=bbr&alpn=h3#Delta",
		"socks5://[2001:db8::1]:1080#Epsilon",
		"socks5://user:another@[2001:db8::1]:1080#Zeta",
		"ss://" + base64.StdEncoding.EncodeToString([]byte("aes-128-gcm:example@two.example.invalid:1234")) + "#Other",
		"vless://broken@bad.invalid:443#Broken",
		"socks5://wrong.invalid:80?unknown=x#Unknown",
		"socks5://wrong.invalid:80#Alpha",
	}
	rows, e := ParseImport(strings.Join(links, "\n"), nil)
	if e != nil || len(rows) != 10 {
		t.Fatal(e)
	}
	var nodes []Node
	for i, r := range rows {
		want := "ready"
		if i == 6 {
			want = "duplicate"
		} else if i > 6 {
			want = "error"
		}
		if r.Status != want || r.Line != i+1 {
			t.Fatalf("%d %s %s", i, r.Status, r.Message)
		}
		if want == "ready" {
			nodes = append(nodes, r.Node)
		}
	}
	if core := os.Getenv("MIHOMO_BIN"); core != "" {
		snap, e := Build(Subscription{Scope: "all", Format: "full"}, nodes, []Policy{{Mode: "select", Default: "DIRECT"}}, false)
		if e != nil {
			t.Fatal(e)
		}
		checkCore(t, core, snap)
	}
}
func TestRefuseAmbiguousInputs(t *testing.T) {
	for _, s := range []string{"proxies: []", "proxies: [{name: hi, type: socks5, server: example.invalid, port: 0}]", "proxies: [{name: hi, type: socks5, server: example.invalid, port: 1, path: example}]", "proxies: [*alias]", "proxies: [{name: hi, type: socks5, server: example.invalid, port: 2}]\n---\nproxies: []", "https://example.invalid/remote"} {
		rows, e := ParseImport(s, nil)
		if e == nil && (len(rows) != 1 || rows[0].Status != "error") {
			t.Fatal("accepted invalid input")
		}
	}
}
func TestEmptyGroupAndDiff(t *testing.T) {
	ns := fixture(t)
	sub := Subscription{Scope: "groups", Groups: []string{"g"}, Format: "provider"}
	if _, e := Build(sub, ns, nil, false); e == nil {
		t.Fatal("empty accepted")
	}
	ns[0].Groups = []string{"g"}
	ns[1].Groups = []string{"g"}
	one, _ := Build(sub, ns, nil, false)
	ns[0].Port++
	ns[1].Disabled = true
	ns[2].Groups = []string{"g"}
	two, _ := Build(sub, ns, nil, false)
	d := two.Compare(one)
	if !d.Dirty || len(d.Added) != 1 || len(d.Removed) != 1 || len(d.Changed) != 1 {
		t.Fatal(d)
	}
}

func TestTransportAndIdentityOptions(t *testing.T) {
	const uuid = "12345678-1234-4234-9234-000000000023"
	key := base64.RawURLEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))
	links := []string{
		"vless://" + uuid + "@edge.example.invalid:443?security=reality&fp=chrome&sni=edge.example.invalid&pbk=" + key + "&sid=a1b2&type=tcp&flow=xtls-rprx-vision#R",
		"vless://" + uuid + "@edge.example.invalid:443?security=tls&sni=edge.example.invalid&type=ws&path=%2Fprivate-ws&host=cdn.example.invalid#W",
		"vless://" + uuid + "@edge.example.invalid:443?security=tls&sni=edge.example.invalid&type=grpc&serviceName=private-grpc#G",
		"ss://" + base64.RawURLEncoding.EncodeToString([]byte("2022-blake3-aes-128-gcm:"+base64.StdEncoding.EncodeToString([]byte("example-pass-key")))) + "@ss.example.invalid:444#A",
		"socks5://fixture-user:fixture-pass@s.example.invalid:1080?tls=1#S",
		"hy2://test-hy2@h.example.invalid:8443?obfs=salamander&obfs-password=fixture-obfs&sni=h.example.invalid&alpn=h3#H",
		"tuic://" + uuid + ":fixture-tuic@t.example.invalid:443?udp_relay_mode=native&congestion_control=bbr&alpn=h3#T",
	}
	encoded := base64.StdEncoding.EncodeToString([]byte(strings.Join(links, "\n")))
	rows, err := ParseImport(encoded+"\n", nil)
	if err != nil || len(rows) != len(links) {
		t.Fatal(err)
	}
	var nodes []Node
	for _, r := range rows {
		if r.Status != "ready" {
			t.Fatal(r.Line, r.Message)
		}
		r.Node.ID = ID()
		nodes = append(nodes, r.Node)
	}
	sub := Subscription{Scope: "all", Format: "full"}
	policies := []Policy{{Mode: "select", Default: "节点选择"}}
	output, err := Build(sub, nodes, policies, false)
	if err != nil {
		t.Fatal(err)
	}
	preview, err := Build(sub, nodes, policies, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{uuid, key, "private-ws", "private-grpc", "fixture-user", "fixture-pass", "fixture-obfs", "fixture-tuic"} {
		if !strings.Contains(output.Data, v) || strings.Contains(preview.Data, v) {
			t.Fatal("preview masking failed")
		}
	}
	if core := os.Getenv("MIHOMO_BIN"); core != "" {
		checkCore(t, core, output)
	}
	for _, badLink := range []string{
		strings.Replace(links[0], "type=tcp", "type=grpc", 1), strings.Replace(links[0], "a1b2", "z", 1), strings.Replace(links[0], key, "short", 1),
		"socks5://user@invalid.example.invalid:1080", "hy2://password@host.invalid:443?insecure=1&allowInsecure=0", "ss://2022-blake3-aes-128-gcm:short@host.invalid:443", "tuic://" + uuid + "@host.invalid:443",
	} {
		if _, err := ParseLink(badLink); err == nil {
			t.Error("accepted invalid transport or identity")
		}
	}
}
