package panel

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"nodehub/internal/catalog"
)

type harness struct {
	t      *testing.T
	st     *Store
	client *http.Client
	ts     *httptest.Server
}

func setup(t *testing.T, dir string, remote bool) *harness {
	t.Helper()
	st, err := NewStore(Options{Dir: dir, RemoteSetup: remote})
	if err != nil {
		t.Fatal(err)
	}
	site, err := NewSite(st, fstest.MapFS{})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(site)
	client := ts.Client()
	client.Jar, _ = cookiejar.New(nil)
	h := &harness{t, st, client, ts}
	t.Cleanup(func() { ts.Close(); st.Close() })
	return h
}
func (h *harness) call(path string, value any, status int) []byte {
	h.t.Helper()
	var req *http.Request
	if value == nil {
		req, _ = http.NewRequest("GET", h.ts.URL+path, nil)
	} else {
		b, e := json.Marshal(value)
		if e != nil {
			h.t.Fatal(e)
		}
		req, _ = http.NewRequest("POST", h.ts.URL+path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-NodeHub", "1")
		req.Header.Set("Origin", h.ts.URL)
	}
	res, err := h.client.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer res.Body.Close()
	b, e := io.ReadAll(res.Body)
	if e != nil {
		h.t.Fatal(e)
	}
	if res.StatusCode != status {
		h.t.Fatalf("%s got %d want %d: %.250s", strings.Split(path, "/s/")[0], res.StatusCode, status, b)
	}
	if !strings.Contains(res.Header.Get("Cache-Control"), "no-store") {
		h.t.Error("missing no-store")
	}
	return b
}
func (h *harness) action(op string, in Request, status int) map[string]any {
	h.t.Helper()
	if in.Rev == 0 {
		in.Rev = h.st.read().Rev
	}
	b := h.call("/api/"+op, in, status)
	var out map[string]any
	if e := json.Unmarshal(b, &out); e != nil {
		h.t.Fatal(e)
	}
	return out
}
func (h *harness) init() {
	h.t.Helper()
	h.call("/api/setup", map[string]string{"password": "test-only-passphrase"}, 200)
}
func TestHealthMatchesOneInstance(t *testing.T) {
	marker := func(h *harness) string {
		t.Helper()
		res, err := h.client.Get(h.ts.URL + "/healthz")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		id := res.Header.Get("X-NodeHub-Instance")
		if res.StatusCode != 200 || res.Header.Get("X-NodeHub-Version") != Version || len(id) != 32 || !strings.Contains(res.Header.Get("Cache-Control"), "no-store") {
			t.Fatal("missing health marker")
		}
		return id
	}
	h := setup(t, t.TempDir(), true)
	id := marker(h)
	if marker(h) != id || marker(setup(t, t.TempDir(), true)) == id {
		t.Fatal("health marker must identify a single running instance")
	}
}

func TestSessions(t *testing.T) {
	dir := t.TempDir()
	h := setup(t, dir, true)
	key, err := os.ReadFile(filepath.Join(dir, "setup.key"))
	if err != nil {
		t.Fatal(err)
	}
	h.call("/api/state", nil, 401)
	h.call("/api/setup", map[string]string{"password": "test-only-passphrase"}, 403)
	h.call("/api/setup", map[string]string{"password": "test-only-passphrase", "key": string(key)}, 200)
	if _, e := os.Stat(filepath.Join(dir, "setup.key")); !os.IsNotExist(e) {
		t.Fatal("unused setup file")
	}
	h.call("/api/setup", map[string]string{}, 409)
	h.call("/api/state", nil, 200)
	h.call("/api/password", map[string]string{"current": "test-only-passphrase", "password": "next-test-password"}, 200)
	h.call("/api/logout", map[string]string{}, 200)
	h.call("/api/state", nil, 401)
	h.call("/api/login", map[string]string{"password": "test-only-passphrase"}, 401)
	h.call("/api/login", map[string]string{"password": "next-test-password"}, 200)
	for _, origin := range []string{"https://other.example.invalid", ""} {
		req, _ := http.NewRequest("POST", h.ts.URL+"/api/logout", strings.NewReader("{}"))
		if origin != "" {
			req.Header.Set("Origin", origin)
			req.Header.Set("X-NodeHub", "1")
		}
		r, err := h.client.Do(req)
		if err != nil || r.StatusCode != 403 {
			t.Fatal("origin check failed")
		}
		r.Body.Close()
	}
	h.call("/api/state", nil, 200)
	for i := 0; i < 8; i++ {
		h.call("/api/login", map[string]string{"password": "wrong"}, 401)
	}
	h.call("/api/login", map[string]string{"password": "wrong"}, 429)
}
func TestPublicationLifecycle(t *testing.T) {
	dir := t.TempDir()
	h := setup(t, dir, false)
	h.init()
	sample, err := os.ReadFile("../../examples/nodes.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var rows []catalog.ImportRow
	if e := json.Unmarshal(h.call("/api/import/preview", Request{Rev: h.st.read().Rev, Text: string(sample)}, 200), &rows); e != nil {
		t.Fatal(e)
	}
	lines := []int{}
	for _, r := range rows {
		lines = append(lines, r.Index)
	}
	h.action("import/apply", Request{Text: string(sample), Indices: lines}, 200)
	h.action("import/apply", Request{Text: string(sample), Indices: lines}, 400)
	state := h.st.read()
	if len(state.Nodes) != 28 {
		t.Fatal("import count")
	}
	ids := []string{}
	for _, n := range state.Nodes[:6] {
		ids = append(ids, n.ID)
	}
	group := h.action("groups/save", Request{Group: catalog.Group{Name: "家庭"}, IDs: ids}, 200)["id"].(string)
	h.action("groups/save", Request{Rev: state.Rev, Group: catalog.Group{Name: "stale"}}, 409)
	full := h.action("subs/save", Request{Sub: catalog.Subscription{Name: "电脑", Scope: "all", Format: "full", PolicyID: "select"}}, 200)["id"].(string)
	router := h.action("subs/save", Request{Sub: catalog.Subscription{Name: "路由器", Scope: "groups", Groups: []string{group}, Format: "provider"}}, 200)["id"].(string)
	h.action("groups/delete", Request{ID: group}, 400)
	h.action("devices/issue", Request{ID: full, Name: "before"}, 400)
	pub := Request{IDs: []string{full, router}}
	h.action("subs/publish", pub, 200)
	issue := func(id string) string {
		return "/s/" + h.action("devices/issue", Request{ID: id, Name: "设备"}, 200)["token"].(string)
	}
	desktop, home := issue(full), issue(router)
	device := h.st.read().Devices[1].ID
	raw := h.call("/api/state", nil, 200)
	preview := h.call("/api/subs/preview", Request{Rev: h.st.read().Rev, IDs: []string{full}}, 200)
	for _, secret := range []string{"example-only-", "12345678-1234", desktop[3:], digest(home[3:]), "argon2id"} {
		if bytes.Contains(raw, []byte(secret)) || bytes.Contains(preview, []byte(secret)) {
			t.Fatal("sensitive data appeared in summary")
		}
	}
	one := h.call(desktop, nil, 200)
	two := h.call(home, nil, 200)
	if !bytes.Contains(one, []byte("proxy-groups:")) || bytes.Contains(two, []byte("proxy-groups:")) || bytes.Count(two, []byte("server:")) != 6 {
		t.Fatal("incorrect format")
	}
	n := h.st.read().Nodes[0]
	n.Server = "changed.example.invalid"
	h.action("nodes/save", Request{Node: n}, 200)
	if !bytes.Equal(one, h.call(desktop, nil, 200)) {
		t.Fatal("draft leaked")
	}
	h.action("nodes/batch", Request{IDs: ids, Mode: "disable"}, 200)
	h.action("subs/publish", pub, 400)
	if !bytes.Equal(one, h.call(desktop, nil, 200)) || !bytes.Equal(two, h.call(home, nil, 200)) {
		t.Fatal("partial commit")
	}
	h.action("nodes/batch", Request{IDs: ids, Mode: "enable"}, 200)
	h.action("subs/publish", pub, 200)
	if !bytes.Contains(h.call(home, nil, 200), []byte(n.Server)) || !bytes.Contains(h.call(desktop, nil, 200), []byte(n.Server)) {
		t.Fatal("refresh failed")
	}
	h.action("devices/revoke", Request{ID: device}, 200)
	h.call(desktop, nil, 404)
	h.action("subs/rollback", Request{ID: full, Version: 1}, 200)
	h.call(desktop, nil, 404)
	h.call(home, nil, 200)
	fresh := "/s/" + h.action("devices/renew", Request{ID: device}, 200)["token"].(string)
	h.call(desktop, nil, 404)
	if !bytes.Equal(one, h.call(fresh, nil, 200)) {
		t.Fatal("rollback")
	}
	h.action("devices/issue", Request{ID: router, Name: "expired", Expires: time.Now().Unix() - 1}, 400)
	backup := h.call("/api/backup", nil, 200)
	if bytes.Contains(backup, []byte("example-only-")) || bytes.Contains(backup, []byte(n.Server)) || bytes.Contains(backup, []byte(home[3:])) {
		t.Fatal("plain text backup")
	}
	restore := t.TempDir()
	if err = os.WriteFile(filepath.Join(restore, "nodehub.db"), backup, 0600); err != nil {
		t.Fatal(err)
	}
	if st, e := NewStore(Options{Dir: restore}); e == nil {
		st.Close()
		t.Fatal("opened without key")
	}
	key, _ := os.ReadFile(filepath.Join(dir, "master.key"))
	if err = os.WriteFile(filepath.Join(restore, "master.key"), key, 0600); err != nil {
		t.Fatal(err)
	}
	restored := setup(t, restore, false)
	restored.call(home, nil, 200)
	restored.call(desktop, nil, 404)
	restored.call(fresh, nil, 200)
	restored.call("/api/state", nil, 401)
	restored.call("/api/login", map[string]string{"password": "test-only-passphrase"}, 200)
	h.action("subs/delete", Request{ID: full}, 200)
	h.call(fresh, nil, 404)
	h.call(home, nil, 200)
}
func TestDemo(t *testing.T) {
	data, _ := os.ReadFile("../../examples/nodes.yaml")
	s, err := NewStore(Options{Demo: true, Sample: data})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if len(s.data.Nodes) != 28 || len(s.data.Releases) != 2 {
		t.Fatal("demo seed")
	}
	if _, err := s.action("nodes/share", Request{Rev: s.data.Rev, ID: s.data.Nodes[1].ID, Name: "手机"}); err != nil {
		t.Fatal(err)
	}
}
