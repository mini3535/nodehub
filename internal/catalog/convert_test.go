package catalog

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

const demoUUID = "12345678-1234-4234-9234-000000000745"
const realityLink = "vless://" + demoUUID + "@edge.example.invalid:1443?encryption=none&flow=xtls-rprx-vision&fp=chrome&pbk=MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY&security=reality&sid=0123abcd&sni=cdn.example.invalid&spx=%2Fdemo-only%3Fx%3D1%26y%3D2&type=tcp#%E7%A4%BA%E4%BE%8B-01"

func TestRealitySharingAndNamePolicy(t *testing.T) {
	same := strings.Replace(realityLink, "edge.", "edge2.", 1)
	lines := strings.Join([]string{realityLink, same, same, "https://example.invalid/secret"}, "\n")
	rows, e := ParseEntries(lines, nil, true)
	if e != nil || len(rows) != 4 {
		t.Fatal(e)
	}
	if rows[0].Name != "示例-01" || rows[0].Node.SpiderX != "/demo-only?x=1&y=2" || !strings.Contains(rows[0].Message, "spx") || rows[1].Name != "示例-01 (2)" || rows[1].Node.Name != rows[1].Name || rows[2].Status != "duplicate" || rows[3].Status != "error" {
		t.Fatal("invalid import names or statuses")
	}
	safe, _ := json.Marshal(rows)
	if strings.Contains(string(safe), demoUUID) || strings.Contains(string(safe), "demo-only") || strings.Contains(string(safe), "/secret") || rows[0].Node.Public().SpiderX != "" {
		t.Fatal("secrets in public response")
	}
	rows, e = ParseEntries(lines, []Node{rows[1].Node}, false)
	if e != nil || rows[1].Status != "duplicate" {
		t.Fatal("matching configuration must be a duplicate")
	}
	long := strings.Repeat("东", 80)
	rows, e = ParseEntries("socks5://one.invalid:1#"+long+"\nsocks5://two.invalid:2#"+long, nil, true)
	if e != nil || utf8.RuneCountInString(rows[1].Name) != 80 || rows[1].Node.Check() != nil {
		t.Fatal("invalid long name")
	}
	for _, bad := range []string{strings.Replace(realityLink, "%2Fdemo-only", "bad", 1), realityLink + "%00", strings.Replace(realityLink, "spx=", "spx=x&spx=", 1), strings.Replace(realityLink, "spx=", "spxx=", 1)} {
		if _, e := ParseLink(bad); e == nil {
			t.Fatal("accepted invalid option")
		}
	}
}

func TestConvertProfiles(t *testing.T) {
	nodes := fixture(t)
	for _, link := range []string{realityLink,
		encodedVLESS(strings.Replace(rocketAddress, "edge.", "legacy.", 1)) + rocketOptions,
		"vmess://" + base64.StdEncoding.EncodeToString([]byte(`{"v":"2","ps":"VMess-WSS","add":"ws.invalid","port":443,"id":"`+demoUUID+`","aid":0,"scy":"auto","net":"ws","type":"none","tls":"tls","host":"www.invalid","path":"/hidden","sni":"ws.invalid","alpn":"h2,http/1.1","fp":"chrome"}`)),
		"vmess://" + demoUUID + "@vm.invalid:8443?encryption=aes-128-gcm&security=tls&type=grpc&serviceName=private-service#VMess-GRPC",
		"vmess://" + demoUUID + "@vm.invalid:80#VMess-TCP",
		"trojan://private-pass%3A%40%2F@edge.invalid:443?type=ws&host=ws.invalid&path=%2Fhidden&sni=edge.invalid&fp=chrome&alpn=h2&allowInsecure=0#Trojan-WS",
		"trojan://private-pass@edge.invalid:443?type=grpc&serviceName=private-service&sni=edge.invalid#Trojan-GRPC",
		"trojan://private-pass@edge.invalid:444?security=tls&type=tcp#Trojan",
		"anytls://private-pass%3A%2F%23@edge.invalid:443?sni=edge.invalid&insecure=0&fp=chrome&alpn=h2#AnyTLS",
		"anytls://private-test@edge.invalid:444#AnyTLS-2",
		"vless://" + demoUUID + "@edge.invalid:443?type=ws&security=tls&path=%2Fhidden%3Fa%3D1%26b%3D2&host=ws.invalid&sni=server.invalid&alpn=h2%2Chttp%2F1.1#WS",
		"vless://" + demoUUID + "@edge.invalid:443?type=grpc&security=tls&serviceName=private-service&packetEncoding=xudp#RPC",
		"ss://aes-256-gcm:abc%23a%2Bb%40%2F%3D@[2001:db8::2]:443#%E5%8A%A0%20%23%2B%25",
		"ss://2022-blake3-aes-128-gcm:" + base64.StdEncoding.EncodeToString([]byte("example-pass-key")) + "@node.invalid:443#SS22",
		"socks5://a%3Ab:secret%40%3A%2B@[2001:db8::1]:8080?udp=0#SOCKS",
		"hy2://a%3Ab%40c%2B%23@host.invalid:8443?obfs=salamander&obfs-password=private-obfs&up=12%20Mbps&down=42%20Mbps&sni=host.invalid&alpn=h3#HY2",
		"tuic://" + demoUUID + ":private-tuic@host.invalid:8443?alpn=h3&congestion_control=bbr&udp_relay_mode=native&zero_rtt_handshake=0&disable_sni=0#TUIC",
	} {
		n, err := ParseLink(link)
		if err != nil {
			t.Fatal(err)
		}
		n.ID = ID()
		nodes = append(nodes, n)
	}
	// Exercise a JSON reload of the stored catalog, notably ALPN lists.
	raw, _ := json.Marshal(nodes)
	nodes = nil
	if err := json.Unmarshal(raw, &nodes); err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"full", "provider", "links", "base64", "singbox"} {
		t.Run(format, func(t *testing.T) {
			sub := Subscription{Scope: "all", Format: format, PolicyID: "a"}
			policies := []Policy{{ID: "a", Mode: "select", Default: "节点选择"}}
			snap, err := Build(sub, nodes, policies, false)
			if err != nil {
				t.Fatal(err)
			}
			masked, err := Build(sub, nodes, policies, true)
			if err != nil {
				t.Fatal(err)
			}
			for _, v := range []string{"demo-only", demoUUID, "private-", "example-only", "/hidden", "0123abcd", "secret"} {
				if strings.Contains(masked.Data, v) {
					t.Fatal("secret in masked content")
				}
			}
			if len(snap.Members) != len(nodes) || masked.Data == snap.Data {
				t.Fatal("members or preview")
			}
			switch format {
			case "links", "base64":
				text := snap.Data
				if format == "base64" {
					text = text[:48] + "\r\n" + text[48:]
				}
				parsed, err := ParseImport(text, nil)
				if err != nil || len(parsed) != len(nodes) {
					t.Fatal("round trip", err)
				}
				for i, row := range parsed {
					if row.Status != "ready" || row.Name != nodes[i].Name || row.Node.Fingerprint() != nodes[i].Fingerprint() {
						t.Fatalf("round trip line %d %s %s", i+1, row.Type, row.Message)
					}
				}
			case "singbox":
				rows, e := ParseImport(snap.Data, nil)
				if e != nil || len(rows) != len(nodes) {
					t.Fatal("read sing-box profile", e, len(rows))
				}
				again := []Node{}
				for _, r := range rows {
					if r.Status != "ready" {
						t.Fatal("read outbound", r.Line, r.Message)
					}
					again = append(again, r.Node)
				}
				round, e := Build(sub, again, policies, false)
				if e != nil || round.Data != snap.Data {
					t.Fatal("sing-box JSON round trip changed", e)
				}
				converted, e := Build(Subscription{Scope: "all", Format: "full", PolicyID: "a"}, again, policies, false)
				if e != nil {
					t.Fatal("sing-box to Mihomo", e)
				}
				if core := os.Getenv("MIHOMO_BIN"); core != "" {
					checkCore(t, core, converted)
				}
				var cfg struct{ Outbounds []struct{ Tag string } }
				if json.Unmarshal([]byte(snap.Data), &cfg) != nil || len(cfg.Outbounds) != len(nodes)+1 {
					t.Fatal("invalid profile")
				}
				for i, n := range nodes {
					if cfg.Outbounds[i+1].Tag != n.Name {
						t.Fatal("outbound order")
					}
				}
				if binary := os.Getenv("SINGBOX_BIN"); binary != "" {
					dir := t.TempDir()
					file := filepath.Join(dir, "profile.json")
					if e := os.WriteFile(file, []byte(snap.Data), 0600); e != nil {
						t.Fatal(e)
					}
					cmd := exec.Command(binary, "check", "-c", file)
					cmd.Dir = dir
					if output, e := cmd.CombinedOutput(); e != nil {
						t.Fatalf("sing-box rejected config %v %s", e, output)
					}
				}
			default:
				if strings.Contains(snap.Data, "demo-only") || !strings.Contains(snap.Data, "xtls-rprx-vision") || !strings.Contains(snap.Data, "0123abcd") {
					t.Fatal("unexpected REALITY mapping")
				}
				if core := os.Getenv("MIHOMO_BIN"); core != "" {
					checkCore(t, core, snap)
				}
			}
		})
	}
	noUDP, _ := ParseLink("anytls://example-only@edge.invalid:444?udp=0#AnyTLS")
	if _, err := Build(Subscription{Scope: "all", Format: "singbox"}, []Node{noUDP}, nil, false); err == nil {
		t.Fatal("AnyTLS UDP restriction lost")
	}
	blocked, _ := ParseLink("socks5://example.invalid:9443?tls=1#test")
	if _, err := Build(Subscription{Scope: "all", Format: "singbox"}, slices.AppendSeq(nodes, slices.Values([]Node{blocked})), nil, false); err == nil {
		t.Fatal("SOCKS5 TLS downgraded")
	}
}

func TestExtraProtocolBoundaries(t *testing.T) {
	vmess := func(s string) string { return "vmess://" + base64.RawURLEncoding.EncodeToString([]byte(s)) }
	plain := "{\"v\":2,\"id\":\"" + demoUUID + "\",\"add\":\"ws.invalid\",\"port\":8443,\"net\":\"ws\",\"aid\":\"0\""
	n, e := ParseLink(vmess(plain+"}") + "#Custom%20Name")
	if e != nil || n.Name != "Custom Name" || n.Options["alterId"] != 0 || n.Options["cipher"] != "auto" {
		t.Fatal("unexpected VMess defaults", e)
	}
	for _, suffix := range []string{",\"port\":1234}", ",\"network\":\"x\"}", ",\"id\":{}}", ",\"tls\":\"reality\"}", ",\"type\":\"http\"}", ",\"scy\":\"unsupported\"}", "}{}"} {
		if _, e := ParseLink(vmess(plain + suffix)); e == nil {
			t.Fatal("invalid VMess accepted")
		}
	}
	for _, raw := range []string{"vmess://not-base64", "trojan://example.invalid:443", "trojan://pswd@example.invalid:443?security=none", "anytls://example.invalid:443", "anytls://user:password@example.invalid:443", "anytls://pswd@example.invalid:443?type=ws", "trojan://pswd@example.invalid:443?type=grpc&mode=multi", "vmess://" + demoUUID + "@example.invalid:443?alterId=-1"} {
		if _, e := ParseLink(raw); e == nil {
			t.Fatal("ambiguous input accepted")
		}
	}
}

func TestSingBoxInputBoundaries(t *testing.T) {
	text := "{\"inbounds\":[{\"listen\":\"0.0.0.0\"}],\"outbounds\":[\n" + strings.Join([]string{
		"{\"type\":\"selector\",\"tag\":\"group\",\"outbounds\":[\"node\"]}",
		"{\"type\":\"direct\",\"tag\":\"out\"}",
		"{\"type\":\"socks\",\"tag\":\"node\",\"server\":\"sample.invalid\",\"server_port\":1080}",
		"{\"type\":\"socks\",\"tag\":\"other\",\"server\":\"example.invalid\",\"server_port\":1080,\"detour\":\"group\"}",
		"{\"type\":\"trojan\",\"server\":\"x.invalid\",\"server_port\":443,\"password\":\"private-secret\",\"tls\":{\"enabled\":false}}",
		"{\"type\":\"socks\",\"version\":\"4\",\"server\":\"x.invalid\",\"server_port\":80}",
		"{\"type\":\"unsupported\",\"tag\":\"never\"}",
	}, ",\n") + "]}"
	rows, e := ParseEntries(text, nil, true)
	if e != nil || len(rows) != 5 {
		t.Fatal("outbound filtering", e, len(rows))
	}
	if rows[0].Line != 4 || rows[0].Type != "socks5" || rows[0].Status != "ready" || rows[0].Node.Source != "singbox" {
		t.Fatal("expected socks5")
	}
	for _, r := range rows[1:] {
		if r.Status != "error" || strings.Contains(r.Message, "private-secret") {
			t.Fatal("unhandled outbound", r.Line)
		}
	}
}
