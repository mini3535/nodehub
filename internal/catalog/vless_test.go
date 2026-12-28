package catalog

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strings"
	"testing"
)

const exampleKey = "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY"
const rocketAddress = "none:" + demoUUID + "@edge.example.invalid:1443"
const rocketOptions = "?remarks=%E7%A4%BA%E4%BE%8B%20A&tls=1&peer=cdn.example.invalid&udp=1&xtls=2&pbk=" + exampleKey + "&sid=0123abcdef&fingerprint=chrome"

func encodedVLESS(address string) string {
	return "vless://" + base64.StdEncoding.EncodeToString([]byte(address))
}

func TestShadowrocketVLESS(t *testing.T) {
	link := encodedVLESS(rocketAddress) + rocketOptions
	standard := "vless://" + demoUUID + "@edge.example.invalid:1443?encryption=none&security=reality&flow=xtls-rprx-vision&fp=chrome&pbk=" + exampleKey + "&sid=0123abcdef&sni=cdn.example.invalid&type=tcp#示例%20A"
	want, err := ParseLink(standard)
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{
		link,
		"VLESS://" + base64.RawURLEncoding.EncodeToString([]byte(rocketAddress)) + rocketOptions,
		"vless://" + url.QueryEscape(base64.StdEncoding.EncodeToString([]byte(rocketAddress))) + rocketOptions,
		encodedVLESS(strings.TrimPrefix(rocketAddress, "none:")) + rocketOptions,
		"vless://" + strings.TrimPrefix(rocketAddress, "none:") + rocketOptions,
		link + "&sni=cdn.example.invalid&fp=chrome&flow=xtls-rprx-vision&security=reality",
	} {
		got, err := ParseLink(raw)
		if err != nil {
			t.Fatal(err)
		}
		if got.Name != "示例 A" || got.Fingerprint() != want.Fingerprint() || got.Source != "link" {
			t.Fatal("encoded and standard nodes differ")
		}
	}
	rows, err := ParseImport(base64.StdEncoding.EncodeToString([]byte(link+"\n"+standard)), nil)
	if err != nil || len(rows) != 2 || rows[0].Status != "ready" || rows[1].Status != "duplicate" {
		t.Fatal("deduplication across formats failed", err)
	}
	for _, format := range []string{"full", "provider", "links", "base64", "singbox"} {
		t.Run(format, func(t *testing.T) {
			in := ConversionInput{Text: link, Sub: Subscription{Format: format}}
			preview, _, err := Convert(in, nil, DefaultPolicies(), true)
			if err != nil || preview.Count != 1 || preview.Invalid != 0 || preview.Blocked != "" {
				t.Fatal("unexpected preview", err)
			}
			public, _ := json.Marshal(preview)
			for _, secret := range []string{demoUUID, exampleKey, "0123abcdef", strings.TrimPrefix(encodedVLESS(rocketAddress), "vless://")} {
				if strings.Contains(string(public), secret) {
					t.Fatal("secret in preview")
				}
			}
			got, _, err := Convert(in, nil, DefaultPolicies(), false)
			if err != nil {
				t.Fatal(err)
			}
			in.Text = standard
			ref, _, err := Convert(in, nil, DefaultPolicies(), false)
			if err != nil || got.Data != ref.Data || got.Data == "" {
				t.Fatal("export changed", err)
			}
			parsed, err := ParseImport(got.Data, nil)
			if err != nil || len(parsed) != 1 || parsed[0].Status != "ready" || parsed[0].Node.Fingerprint() != want.Fingerprint() {
				t.Fatal("round trip changed node", err)
			}
		})
	}
}

func TestVLESSVariants(t *testing.T) {
	addr := encodedVLESS("none:" + demoUUID + "@[2001:db8::11]:443")
	n, err := ParseLink(addr + "/?tls=true&xtls=0&udp=0&remark=Office%2BHome&peer=ws.example.invalid&type=ws&path=%2Fpath&host=ws.example.invalid")
	if err != nil || n.Name != "Office+Home" || n.Server != "2001:db8::11" || n.Port != 443 || n.Options["udp"] != false || n.Options["tls"] != true || n.Options["network"] != "ws" || n.Options["flow"] != nil || n.Options["reality-opts"] != nil || n.Options["servername"] != "ws.example.invalid" {
		t.Fatal("WS TLS mapping", err)
	}
	plain, err := ParseLink(addr + "?tls=0&remarks=old#New%20%40%20Home")
	if err != nil || plain.Name != "New @ Home" || plain.Options["tls"] != nil || plain.Options["flow"] != nil {
		t.Fatal("fragment or cleartext changed", err)
	}
	noTLSFlag := strings.Replace(rocketOptions, "&tls=1", "", 1)
	real, err := ParseLink(addr + strings.Replace(noTLSFlag, "fingerprint=", "client-fingerprint=", 1))
	if err != nil || real.Options["tls"] != true || real.Options["flow"] != "xtls-rprx-vision" || object(real.Options, "reality-opts")["short-id"] != "0123abcdef" {
		t.Fatal("REALITY inference", err)
	}
}

func TestBadVLESSDoesNotLeak(t *testing.T) {
	base := encodedVLESS(rocketAddress)
	link := base + rocketOptions
	for _, input := range []string{
		"vless://not-valid!", "vless://%zz", "vless://%0A" + strings.TrimPrefix(base, "vless://"),
		encodedVLESS("private-input"), encodedVLESS("other:" + demoUUID + "@edge.invalid:443"),
		encodedVLESS("none:bad@edge.invalid:443"), encodedVLESS(rocketAddress + "?insecure=1"),
		encodedVLESS(rocketAddress + "#private-input"), encodedVLESS(rocketAddress + "@test.invalid:80"),
		encodedVLESS(rocketAddress + "\n" + rocketAddress), encodedVLESS(rocketAddress + "00"),
		encodedVLESS("none:" + demoUUID + "@edge.invalid"), encodedVLESS("none:" + demoUUID + "@edge.invalid:0"),
		link + "&fp=ios", link + "&sni=second.invalid", link + "&flow=other", link + "&security=tls", link + "&security=none",
		link + "&tls=1", link + "&remarks=other", link + "&type=ws", link + "&unsupported=private-input",
		base + "?xtls=2", base + "?tls=0&security=tls", base + "?tls=1&security=none", base + "?tls=maybe", base + "?xtls=1&tls=1", base + "?xtls=3&tls=1",
		base + "?xtls=0&flow=xtls-rprx-vision&tls=1", base + "?sid=aabb&tls=1", base + "?security=reality", base + "?tls=1&pbk=",
		strings.Replace(link, "tls=1", "tls=0", 1), strings.Replace(link, exampleKey, "bad", 1), strings.Replace(link, "0123abcdef", "z", 1),
		strings.Replace(link, "&fingerprint=chrome", "", 1), strings.Replace(link, "&peer=cdn.example.invalid", "", 1),
		"vmess://" + demoUUID + "@test.invalid:80?tls=1&xtls=2", "socks5://test.invalid:80?remarks=test",
	} {
		rows, err := ParseImport(input, nil)
		if err != nil || len(rows) != 1 || rows[0].Status != "error" || rows[0].Message == "" || rows[0].Name != "" {
			t.Fatalf("expected an error for fixture %q: %v", input, err)
		}
		public, _ := json.Marshal(rows)
		for _, secret := range []string{demoUUID, exampleKey, "0123abcdef", "private-input", strings.TrimPrefix(base, "vless://")} {
			if strings.Contains(string(public), secret) {
				t.Fatal("invalid row leaked input")
			}
		}
	}
}
