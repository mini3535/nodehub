package panel

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
	"nodehub/internal/catalog"
)

func TestPublishedChains(t *testing.T) {
	h := setup(t, t.TempDir(), false)
	h.init()
	var ids []string
	for _, name := range []string{"entry", "middle", "exit"} {
		n := catalog.Node{Name: name, Type: "socks5", Server: name + ".example.invalid", Port: 1080, Options: map[string]any{"username": "fake-user", "password": "example-password"}}
		ids = append(ids, h.action("nodes/save", Request{Node: n}, 200)["id"].(string))
	}
	for _, c := range []catalog.Chain{{Name: "bad", Nodes: ids[:1]}, {Name: "repeat", Nodes: []string{ids[1], ids[1]}}, {Name: "REJECT", Nodes: ids}, {Name: "NH · a", Nodes: ids}, {Name: "unknown", Nodes: []string{ids[1], "removed"}}} {
		h.action("chains/save", Request{Chain: c}, 400)
	}
	routes := []catalog.Chain{{Name: "主线", Nodes: ids}, {Name: "备选", Nodes: []string{ids[0], ids[2]}}}
	for i, c := range routes {
		routes[i].ID = h.action("chains/save", Request{Chain: c}, 200)["id"].(string)
	}
	refs := []string{routes[0].ID, routes[1].ID}
	h.action("nodes/batch", Request{IDs: ids, Mode: "delete"}, 400)
	sub := catalog.Subscription{Scope: "chains", PolicyID: "select", Chains: refs}
	for _, format := range []string{"provider", "links", "base64"} {
		sub.Format = format
		sub.Name = format
		h.action("subs/save", Request{Sub: sub}, 400)
	}
	for _, format := range []string{"full", "singbox"} {
		sub.Name = format
		sub.Format = format
		id := h.action("subs/save", Request{Sub: sub}, 200)["id"].(string)
		publish := Request{IDs: []string{id}}
		h.action("chains/delete", Request{ID: refs[0]}, 400)
		preview := h.call("/api/subs/preview", Request{Rev: h.st.read().Rev, IDs: publish.IDs}, 200)
		if bytes.Contains(preview, []byte("example-password")) || bytes.Contains(preview, []byte("fake-user")) || !bytes.Contains(preview, []byte("••••")) {
			t.Fatal("unsafe preview")
		}
		h.action("subs/publish", publish, 200)
		link := "/s/" + h.action("devices/issue", Request{ID: id, Name: format}, 200)["token"].(string)
		config := h.call(link, nil, 200)
		if !bytes.Contains(config, []byte("example-password")) {
			t.Fatal("credentials missing")
		}
		var proxies []map[string]any
		var names []string
		nameKey, via := "name", "dialer-proxy"
		if format == "full" {
			var doc struct {
				Proxies []map[string]any `yaml:"proxies"`
				Groups  []struct {
					Proxies []string `yaml:"proxies"`
				} `yaml:"proxy-groups"`
			}
			if err := yaml.Unmarshal(config, &doc); err != nil || len(doc.Groups) != 1 {
				t.Fatal("YAML", err)
			}
			proxies = doc.Proxies
			names = doc.Groups[0].Proxies
			if core := os.Getenv("MIHOMO_BIN"); core != "" {
				checkGroup(t, startCore(t, core, config), "节点选择", []string{"主线", "备选"})
			}
		} else {
			var doc struct {
				Outbounds []map[string]any `json:"outbounds"`
			}
			if err := json.Unmarshal(config, &doc); err != nil || len(doc.Outbounds) != 6 {
				t.Fatal("JSON", err)
			}
			proxies = doc.Outbounds[1:]
			for _, v := range doc.Outbounds[0]["outbounds"].([]any) {
				names = append(names, v.(string))
			}
			nameKey, via = "tag", "detour"
			if core := os.Getenv("SINGBOX_BIN"); core != "" {
				path := filepath.Join(t.TempDir(), "profile.json")
				if err := os.WriteFile(path, config, 0600); err != nil {
					t.Fatal(err)
				}
				if out, err := exec.Command(core, "check", "-c", path).CombinedOutput(); err != nil {
					t.Fatalf("sing-box check: %v %s", err, out)
				}
			}
		}
		if !slices.Equal(names, []string{"主线", "备选"}) || len(proxies) != 5 {
			t.Fatal("intermediate hop exposed as an exit")
		}
		for i, name := range []string{"entry", "middle", "exit", "entry", "exit"} {
			if proxies[i]["server"] != name+".example.invalid" {
				t.Fatal("wrong hop order")
			}
			if i == 0 || i == 3 {
				if proxies[i][via] != nil {
					t.Fatal("wrong entry")
				}
			} else if proxies[i][via] != proxies[i-1][nameKey] {
				t.Fatal("wrong hop reference")
			}
		}
		h.action("nodes/batch", Request{IDs: ids[:1], Mode: "disable"}, 200)
		h.action("subs/publish", publish, 400)
		if !bytes.Equal(config, h.call(link, nil, 200)) {
			t.Fatal("release modified by draft change")
		}
		h.action("nodes/batch", Request{IDs: ids[:1], Mode: "enable"}, 200)
		changed := routes[0]
		changed.Nodes = slices.Clone(changed.Nodes)
		slices.Reverse(changed.Nodes)
		h.action("chains/save", Request{Chain: changed}, 200)
		diff := h.call("/api/subs/preview", Request{Rev: h.st.read().Rev, IDs: publish.IDs}, 200)
		if !strings.Contains(string(diff), `"changed":["主线"]`) {
			t.Fatal("order change missing from diff")
		}
		h.action("subs/publish", publish, 200)
		if bytes.Equal(config, h.call(link, nil, 200)) {
			t.Fatal("order change not published")
		}
		h.action("subs/rollback", Request{ID: id, Version: 1}, 200)
		if !bytes.Equal(config, h.call(link, nil, 200)) {
			t.Fatal("rollback failed")
		}
		h.action("chains/save", Request{Chain: routes[0]}, 200)
		h.action("subs/delete", Request{ID: id}, 200)
	}
	for _, id := range refs {
		h.action("chains/delete", Request{ID: id}, 200)
	}
	h.action("nodes/batch", Request{IDs: ids, Mode: "delete"}, 200)
}
