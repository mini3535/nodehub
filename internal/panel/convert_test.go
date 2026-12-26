package panel

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"nodehub/internal/catalog"
)

const convertAlpha = "socks5://example:private-test-pass@one.example.invalid:1080#Alpha"
const convertBeta = "vless://12345678-1234-4234-9234-000000000745@two.example.invalid:8443?type=raw&security=reality&fp=chrome&pbk=MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY&sid=0123abcd&sni=cdn.invalid&spx=%2Fprivate-test-path#Beta"

func convertInput(format, text string) Request {
	return Request{Text: text, Name: "Desk", Sub: catalog.Subscription{Name: "share-" + format, Format: format, PolicyID: "select"}}
}
func checkPreview(t *testing.T, h *harness, in Request) catalog.Conversion {
	t.Helper()
	in.Rev = h.st.read().Rev
	raw := h.call("/api/convert/preview", in, 200)
	for _, secret := range []string{"private-test-", "12345678-1234-4234-9234", "0123abcd", "MDEyMzQ1", "/source-token", "https://source.example.invalid"} {
		if bytes.Contains(raw, []byte(secret)) {
			t.Fatal("sensitive material present in preview")
		}
	}
	var c catalog.Conversion
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	return c
}
func TestConvertedSubscriptions(t *testing.T) {
	h := setup(t, t.TempDir(), false)
	in := convertInput("full", convertAlpha+"\n"+convertBeta)
	for _, op := range []string{"read", "preview", "issue", "export", "forget"} {
		h.call("/api/convert/"+op, in, 401)
	}
	h.init()
	for i, format := range []string{"full", "provider", "links", "base64", "singbox"} {
		t.Run(format, func(t *testing.T) {
			in := convertInput(format, convertAlpha+"\n"+convertBeta)
			if i%2 == 1 {
				in.Text = convertBeta + "\n" + convertAlpha
			}
			state := h.st.read()
			report := checkPreview(t, h, in)
			if report.Count != 2 || report.New != map[bool]int{true: 2}[i == 0] || report.Blocked != "" || !strings.Contains(report.Data, "••••") {
				t.Fatal("incorrect preview")
			}
			if (len(report.Warnings) > 0) != (format != "links" && format != "base64") {
				t.Fatal("missing format warning")
			}
			actual := h.action("convert/export", in, 200)["data"].(string)
			if actual == report.Data || h.st.read().Rev != state.Rev {
				t.Fatal("preview/export modified catalog or masked export")
			}
			in.Rev = state.Rev
			result := h.action("convert/issue", in, 200)
			h.action("convert/issue", in, 409)
			next := h.st.read()
			if next.Rev != state.Rev+1 || len(next.Nodes) != 2 || len(next.Devices) != i+1 || len(next.Subs) != i+1 || len(next.Releases) != i+1 {
				t.Fatal("incorrect transaction")
			}
			id, token := result["id"].(string), result["token"].(string)
			sub := next.sub(id)
			if sub.Scope != "nodes" || !sub.Ordered || sub.Current != 1 || sub.Format != format || len(sub.Nodes) != 2 {
				t.Fatal("incorrect subscription")
			}
			if !strings.HasPrefix(in.Text, map[string]string{"Alpha": "socks5", "Beta": "vless"}[next.node(sub.Nodes[0]).Name]) {
				t.Fatal("source order lost")
			}
			path := "/s/" + token
			if string(h.call(path, nil, 200)) != actual {
				t.Fatal("export and published data differ")
			}
			resp, e := h.client.Head(h.ts.URL + path)
			if e != nil {
				t.Fatal(e)
			}
			resp.Body.Close()
			if resp.StatusCode != 200 || resp.ContentLength != int64(len(actual)) || !strings.HasPrefix(resp.Header.Get("Content-Type"), report.MIME+";") || !strings.Contains(resp.Header.Get("Content-Disposition"), report.Filename) {
				t.Fatal("invalid response metadata")
			}
			h.action("devices/revoke", Request{ID: next.Devices[0].ID}, 200)
			h.call(path, nil, 404)
			if bytes.Contains(h.call("/api/state", nil, 200), []byte("private-test-")) {
				t.Fatal("secret in node list")
			}
		})
	}
}
func TestConversionRulesAndRollback(t *testing.T) {
	h := setup(t, t.TempDir(), false)
	h.init()
	in := convertInput("full", strings.Join([]string{convertAlpha, convertAlpha, "vless://invalid@node.invalid:80#Broken", convertBeta, "socks5://third.invalid:1080#ALPHA-03"}, "\n"))
	in.Include = "aLpH"
	in.Exclude = "-03"
	in.Protocol = "socks5"
	c := checkPreview(t, h, in)
	if c.New != 1 || c.Invalid != 1 || c.Filtered != 2 || c.Duplicates != 1 || c.Rows[2].Line != 3 || c.Rows[3].Status != "filtered" {
		t.Fatal("wrong filters/diagnostics")
	}
	before := h.st.read()
	h.action("convert/export", in, 400)
	h.action("convert/issue", in, 400)
	in.SkipInvalid = true
	in.Expires = time.Now().Add(-time.Hour).Unix()
	h.action("convert/issue", in, 400)
	var count int
	if err := h.st.db.QueryRow("SELECT count(*) FROM releases").Scan(&count); err != nil || count != 0 {
		t.Fatal("orphaned release", err)
	}
	if got := h.st.read(); got.Rev != before.Rev || len(got.Nodes)+len(got.Subs)+len(got.Devices) != 0 {
		t.Fatal("failed conversion mutated state")
	}
	in.Expires = time.Now().Add(time.Hour).Unix()
	result := h.action("convert/issue", in, 200)
	path := "/s/" + result["token"].(string)
	first := string(h.call(path, nil, 200))
	if !strings.Contains(first, "private-test-pass") || strings.Contains(first, "Beta") {
		t.Fatal("bad filter result")
	}
	d := h.st.read()
	id := d.Nodes[0].ID
	if len(d.Nodes) != 1 || d.Devices[0].Expires != in.Expires {
		t.Fatal("saved filtered rows or missing expiry")
	}
	collide := convertInput("links", "socks5://other.invalid:443#Alpha")
	for _, txt := range []string{collide.Text, strings.Replace(convertAlpha, "#Alpha", "#Alias", 1)} {
		collide.Text = txt
		if checkPreview(t, h, collide).Blocked == "" {
			t.Fatal("unannounced library conflict")
		}
		h.action("convert/issue", collide, 400)
		h.action("convert/export", collide, 200)
		collide.ResolveNames = true
		resolved := checkPreview(t, h, collide)
		if resolved.Blocked != "" || len(resolved.Warnings) == 0 || resolved.CanResolve {
			t.Fatal("explicit name resolution failed")
		}
		if resolved.Rows[0].Name != map[bool]string{true: "Alpha (2)", false: "Alpha"}[resolved.New == 1] {
			t.Fatal("wrong collision name")
		}
		collide.ResolveNames = false
	}
	library := convertInput("base64", "")
	library.IDs = []string{id}
	if checkPreview(t, h, library).New != 0 {
		t.Fatal("library selection created extra entry")
	}
	h.action("convert/issue", library, 200)
	h.action("nodes/batch", Request{IDs: library.IDs, Mode: "disable"}, 200)
	h.action("convert/issue", library, 400)
	h.action("convert/issue", convertInput("links", convertAlpha), 400)
	if string(h.call(path, nil, 200)) != first {
		t.Fatal("draft leaked into published URL")
	}
	h.action("nodes/batch", Request{IDs: library.IDs, Mode: "enable"}, 200)
	n := d.Nodes[0]
	n.Server = "new.example.invalid"
	h.action("nodes/save", Request{Node: n}, 200)
	h.action("subs/publish", Request{IDs: []string{result["id"].(string)}}, 200)
	if data := string(h.call(path, nil, 200)); !strings.Contains(data, "new.example.invalid") {
		t.Fatal("published change missing")
	}
	h.action("subs/rollback", Request{ID: result["id"].(string), Version: 1}, 200)
	if string(h.call(path, nil, 200)) != first {
		t.Fatal("snapshot rollback failed")
	}
}
func TestExplicitSources(t *testing.T) {
	h := setup(t, t.TempDir(), false)
	h.init()
	c := h.ts.Config.Handler.(*Site).sources
	calls := []string{}
	c.fetch = func(ctx context.Context, u *url.URL, left int) ([]byte, error) {
		if _, ok := ctx.Deadline(); !ok || left > inputLimit {
			return nil, errors.New("no budget")
		}
		calls = append(calls, u.Path)
		switch u.Path {
		case "/source-token":
			return []byte(base64.StdEncoding.EncodeToString([]byte(convertBeta + "\n" + convertAlpha))), nil
		case "/yaml":
			return []byte("proxy-providers:\n  extra: {type: http, url: https://another.invalid/ignored}\nproxies:\n  - {type: socks5, name: Third, server: three.example.invalid, port: 1234}"), nil
		default:
			return nil, errors.New(u.String())
		}
	}
	const remote = "https://source.example.invalid/source-token?key=private-test-url"
	in := convertInput("links", convertAlpha+"\r\n"+remote+"\n\n# local\nsocks5://local.example.invalid:1234#Local\nhttps://source.example.invalid/yaml")
	if checkPreview(t, h, in).Invalid != 2 || len(calls) != 0 {
		t.Fatal("implicit request")
	}
	in.Indices = []int{2, 6}
	current := h.st.read().Rev
	key := h.action("convert/read", in, 200)["ticket"].(string)
	in.Ticket = key
	h.action("convert/preview", in, 400)
	in.Text = ""
	report := checkPreview(t, h, in)
	if report.Count != 4 || report.Duplicates != 1 || report.Rows[1].SourceLine != 2 || report.Rows[3].Line != 5 || report.Rows[4].Line != 4 || report.Rows[4].SourceLine != 6 {
		t.Fatal("incorrect source line metadata or count")
	}
	if got := []string{report.Rows[0].Name, report.Rows[1].Name, report.Rows[3].Name, report.Rows[4].Name}; !slices.Equal(got, []string{"Alpha", "Beta", "Local", "Third"}) {
		t.Fatal("merge order", got)
	}
	data := h.action("convert/export", in, 200)["data"].(string)
	if current != h.st.read().Rev || strings.Contains(data, "source-token") || strings.Contains(data, "another.invalid") {
		t.Fatal("source persisted or nested reference copied")
	}
	issued := h.action("convert/issue", in, 200)
	h.action("convert/forget", in, 200)
	h.action("convert/export", in, 400)
	if body := string(h.call("/s/"+issued["token"].(string), nil, 200)); body != data || !slices.Equal(calls, []string{"/source-token", "/yaml"}) {
		t.Fatal("unexpected source request or snapshot")
	}
	second := h.action("convert/read", Request{Text: remote, Indices: []int{1}}, 200)["ticket"].(string)
	h.call("/api/logout", map[string]string{}, 200)
	h.call("/api/login", map[string]string{"password": "test-only-passphrase"}, 200)
	in.Ticket = second
	h.action("convert/preview", in, 400)
	failed := h.action("convert/read", Request{Text: "https://source.example.invalid/private-test-url", Indices: []int{1}}, 400)
	if strings.Contains(failed["error"].(string), "private-test") {
		t.Fatal("remote URL in error")
	}
}
func TestSourceLimits(t *testing.T) {
	c := newSources()
	ctx := t.Context()
	const remote = "https://source.example.invalid/archive"
	for _, raw := range []string{"http://example.invalid/", "https://localhost/", "https://one.local/", "https://private.lan/", "https://user:password@example.invalid/", "https://example.invalid/#fragment", "https://[::1]/", "https://192.168.1.1/", "https://example.invalid:65536/"} {
		if _, e := subscriptionURL(raw); e == nil {
			t.Fatalf("invalid source accepted %s", raw)
		}
	}
	for _, addr := range []string{"127.0.0.1", "0.0.0.0", "10.20.30.40", "169.254.169.254", "192.0.2.1", "100.70.1.1", "198.18.0.2", "::ffff:127.0.0.1", "::", "fc00::1", "fe80::1", "2001:db8::42", "64:ff9b::a00:1"} {
		if publicEndpoint(netip.MustParseAddr(addr)) {
			t.Error("reserved address", addr)
		}
	}
	for _, addr := range []string{"1.1.1.1", "2606:4700:4700::1111"} {
		if !publicEndpoint(netip.MustParseAddr(addr)) {
			t.Error("public address rejected")
		}
	}
	c.fetch = func(context.Context, *url.URL, int) ([]byte, error) {
		t.Fatal("read before validation")
		return nil, nil
	}
	for _, indices := range [][]int{{}, {1, 2}, {1, 1}, {-1}, {1, 2, 3, 4, 5, 6, 7, 8, 9}} {
		if _, e := c.read(ctx, remote, indices); e == nil {
			t.Fatal("invalid indices accepted")
		}
	}
	c.fetch = func(_ context.Context, _ *url.URL, left int) ([]byte, error) { return make([]byte, left+1), nil }
	if _, e := c.read(ctx, convertAlpha+"\n"+remote, []int{2}); e == nil {
		t.Fatal("oversized content allowed")
	}
	ticket := c.remember("owner", nil)
	if _, e := c.access("other", ticket, true); e == nil {
		t.Fatal("unexpected access")
	}
	c.mu.Lock()
	item := c.items[ticket]
	item.expires = time.Now().Add(-time.Second)
	c.items[ticket] = item
	c.mu.Unlock()
	if _, e := c.access("owner", ticket, false); e == nil {
		t.Fatal("expired ticket")
	}
	for range 6 {
		c.remember("owner", nil)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.items) != 4 {
		t.Fatal("cache not bounded")
	}
}

func TestConvertedDeviceExpiry(t *testing.T) {
	h := setup(t, t.TempDir(), false)
	h.init()
	in := convertInput("links", convertAlpha)
	in.Expires = time.Now().Unix() + 900
	created := h.action("convert/issue", in, 200)
	path := "/s/" + created["token"].(string)
	other := h.action("devices/issue", Request{ID: created["id"].(string), Name: "Another"}, 200)
	first := h.call(path, nil, 200)
	// Move this test fixture across its expiry boundary without a wall-clock sleep.
	err := h.st.write(h.st.read().Rev, func(d *Data, _ *sql.Tx) error {
		for i := range d.Devices {
			if d.Devices[i].Name == in.Name {
				d.Devices[i].Expires = time.Now().Unix()
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	h.call(path, nil, 404)
	if !bytes.Equal(first, h.call("/s/"+other["token"].(string), nil, 200)) {
		t.Fatal("expiry affected another device")
	}
}
