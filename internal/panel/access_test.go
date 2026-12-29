package panel

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nodehub/internal/catalog"
)

func (h *harness) visitor() *harness {
	jar, _ := cookiejar.New(nil)
	return &harness{h.t, h.st, &http.Client{Transport: h.client.Transport, Jar: jar}, h.ts}
}
func (h *harness) testSub(label string) string {
	n := catalog.Node{Name: label, Type: "socks5", Server: label + ".example.invalid", Port: 1212, Options: map[string]any{"username": "example", "password": "local-only-" + label}}
	id := h.action("nodes/save", Request{Node: n}, 200)["id"].(string)
	return h.action("nodes/share", Request{ID: id, Name: label}, 200)["id"].(string)
}
func (h *harness) addUser(name string, subs []string, limit int) UserSpec {
	u := UserSpec{Name: name, Limit: limit, Subs: subs}
	u.ID = h.action("users/save", Request{User: u, Password: name + "-unit-test-password"}, 200)["id"].(string)
	return u
}
func (h *harness) loginAs(name string) *harness {
	user := h.visitor()
	user.call("/api/login", map[string]string{"username": name, "password": name + "-unit-test-password"}, 200)
	return user
}
func (h *harness) portalLink(op, id string, status int) string {
	h.t.Helper()
	raw := h.call("/api/me/"+op, map[string]any{"id": id, "name": "phone"}, status)
	if status != 200 || op == "revoke" {
		return ""
	}
	var result struct{ Token string }
	if json.Unmarshal(raw, &result) != nil || len(result.Token) != 43 {
		h.t.Fatal("missing link")
	}
	return "/s/" + result.Token
}
func TestUserScopeAndLifecycle(t *testing.T) {
	h := setup(t, t.TempDir(), false)
	h.init()
	a, b := h.testSub("allowed"), h.testSub("unrelated")
	u := h.addUser("Alice", []string{a}, 1)
	v := h.addUser("Bob", []string{b}, 2)
	alice, bob := h.loginAs(u.Name), h.loginAs(v.Name)
	for _, path := range []string{"/api/state", "/api/diagnostics", "/api/backup", "/api/node", "/api/probes"} {
		alice.call(path, nil, 403)
	}
	for _, path := range []string{"/api/subs/publish", "/api/users/save", "/api/devices/issue", "/api/convert/read", "/api/probes/issue"} {
		alice.call(path, Request{}, 403)
	}
	info := alice.call("/api/me", nil, 200)
	if !bytes.Contains(info, []byte(a)) || bytes.Contains(info, []byte(b)) {
		t.Fatal("member subscription scope")
	}
	for _, s := range []string{"Bob", "unrelated", "local-only-", "generation", "argon2id", "digest", ".invalid", "policies", "nodes"} {
		if bytes.Contains(info, []byte(s)) {
			t.Fatalf("unexpected field %s", s)
		}
	}
	admin := string(h.call("/api/state", nil, 200))
	if strings.Contains(admin, "argon2id") || strings.Contains(admin, "generation") || strings.Contains(admin, "digest") {
		t.Fatal("unredacted state")
	}
	alice.portalLink("issue", b, 400)
	raw := alice.portalLink("issue", a, 200)
	if !bytes.Contains(bob.call(raw, nil, 200), []byte("local-only-allowed")) {
		t.Fatal("missing release")
	}
	id := h.st.read().Devices[0].ID
	alice.portalLink("issue", a, 400)
	bob.portalLink("renew", id, 400)
	bob.portalLink("revoke", id, 400)
	h.action("devices/issue", Request{ID: a, UserID: v.ID, Name: "invalid"}, 400)
	h.action("devices/issue", Request{ID: a, UserID: u.ID, Name: "extra"}, 400)
	next := alice.portalLink("renew", id, 200)
	h.call(raw, nil, 404)
	h.call(next, nil, 200)
	alice.portalLink("revoke", id, 200)
	h.call(next, nil, 404)
	next = alice.portalLink("issue", a, 200)
	u.Subs = []string{}
	h.action("users/save", Request{User: u}, 200)
	h.call(next, nil, 404)
	alice.call("/api/me", nil, 401)
	u.Subs = []string{a}
	u.Expires = time.Now().Unix() + 900
	h.action("users/save", Request{User: u}, 200)
	h.call(next, nil, 404)
	alice = h.loginAs(u.Name)
	next = alice.portalLink("issue", a, 200)
	if h.st.read().Devices[0].Expires != u.Expires {
		t.Fatal("user expiry not applied")
	}
	u.Disabled = true
	h.action("users/save", Request{User: u}, 200)
	h.call(next, nil, 404)
	alice.call("/api/me", nil, 401)
	u.Disabled = false
	h.action("users/save", Request{User: u}, 200)
	h.call(next, nil, 404)
	bob.call("/api/me", nil, 200)
	h.call("/api/state", nil, 200)
	other := bob.portalLink("issue", b, 200)
	h.action("users/delete", Request{ID: v.ID}, 200)
	h.call(other, nil, 404)
	bob.call("/api/me", nil, 401)
	h.action("subs/delete", Request{ID: a}, 200)
	if len(h.st.read().Users[0].Subs) != 0 {
		t.Fatal("dangling grant")
	}
}
func TestUserPasswordAndValidation(t *testing.T) {
	h := setup(t, t.TempDir(), false)
	h.init()
	for _, name := range []string{"admin", "ADMIN", "管理员", "a b", "", "x"} {
		h.action("users/save", Request{User: UserSpec{Name: name, Limit: 2}, Password: "not-a-real-password"}, 400)
	}
	u := h.addUser("测试账号", nil, 2)
	h.action("users/save", Request{User: UserSpec{Name: u.Name, Limit: 1}, Password: "not-a-real-password"}, 400)
	h.action("users/save", Request{User: u, Password: "short"}, 400)
	old, active := h.loginAs(u.Name), h.loginAs(u.Name)
	active.call("/api/password", map[string]string{"current": u.Name + "-unit-test-password", "password": "new-example-password"}, 200)
	old.call("/api/me", nil, 401)
	active.call("/api/me", nil, 200)
	active.call("/api/state", nil, 403)
	h.call("/api/state", nil, 200)
	h.action("users/save", Request{User: u, Password: "reset-example-password"}, 200)
	active.call("/api/me", nil, 401)
	active.call("/api/login", map[string]string{"username": u.Name, "password": "new-example-password"}, 401)
	active.call("/api/login", map[string]string{"username": u.Name, "password": "reset-example-password"}, 200)
	active.call("/api/logout", map[string]string{}, 200)
	active.call("/api/me", nil, 401)
}

func TestMemberRestoreAndExpiredGrants(t *testing.T) {
	dir := t.TempDir()
	admin := setup(t, dir, false)
	admin.init()
	sub := admin.testSub("restored")
	u := admin.addUser("Example", []string{sub}, 2)
	member := admin.loginAs(u.Name)
	link := member.portalLink("issue", sub, 200)
	raw := admin.call("/api/backup", nil, 200)
	source := filepath.Join(t.TempDir(), "backup.db")
	key := filepath.Join(dir, "master.key")
	if err := os.WriteFile(source, raw, 0600); err != nil {
		t.Fatal(err)
	}
	for _, keep := range []bool{false, true} {
		dest := filepath.Join(t.TempDir(), "restored")
		if err := Restore(source, key, dest, keep); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(key)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dest, "master.key"), data, 0600); err != nil {
			t.Fatal(err)
		}
		restored := setup(t, dest, false)
		restored.call("/api/login", map[string]string{"username": "admin", "password": "test-only-passphrase"}, 200)
		if keep {
			restored.loginAs(u.Name).call("/api/me", nil, 200)
			restored.call(link, nil, 200)
		} else {
			restored.visitor().call("/api/login", map[string]string{"username": u.Name, "password": u.Name + "-unit-test-password"}, 401)
			restored.call(link, nil, 404)
			restored.action("users/save", Request{User: u}, 200)
			restored.call(link, nil, 404)
			restored.loginAs(u.Name).portalLink("issue", sub, 200)
		}
	}
	// Expire a fixture without wall-clock sleeps. Extending a previously expired
	// account must not silently bring back links that stopped working.
	if err := admin.st.write(0, func(d *Data, _ *sql.Tx) error {
		d.user(u.ID).Expires = time.Now().Unix() - 1
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	member.call("/api/me", nil, 401)
	admin.call(link, nil, 404)
	admin.action("users/save", Request{User: u}, 200)
	admin.call(link, nil, 404)
}

func TestAccountSwitchBetweenTabs(t *testing.T) {
	h := setup(t, t.TempDir(), false)
	h.init()
	sub := h.testSub("joint")
	a := h.addUser("one", []string{sub}, 1)
	b := h.addUser("two", []string{sub}, 1)
	tab := h.loginAs(a.Name)
	var session struct{ Account string }
	if err := json.Unmarshal(tab.call("/api/session", nil, 200), &session); err != nil || session.Account != a.ID {
		t.Fatal("account identifier")
	}
	tab.call("/api/login", map[string]string{"username": b.Name, "password": b.Name + "-unit-test-password"}, 200)
	for _, op := range []string{"me/issue", "logout", "password"} {
		body := "{}"
		if op == "me/issue" {
			body = `{"id":"` + sub + `","name":"phone"}`
		}
		req, err := http.NewRequest("POST", h.ts.URL+"/api/"+op, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-NodeHub", "1")
		req.Header.Set("X-NodeHub-Account", session.Account)
		resp, err := tab.client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 401 {
			t.Fatalf("%s returned %d", op, resp.StatusCode)
		}
	}
	tab.call("/api/me", nil, 200)
	tab.portalLink("issue", sub, 200)
}
