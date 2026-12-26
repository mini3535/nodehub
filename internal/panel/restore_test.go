package panel

import (
	"bytes"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"nodehub/internal/catalog"
)

func TestOfflineRecovery(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "original")
	h := setup(t, dir, true)
	key := filepath.Join(dir, "master.key")
	setupKey, err := os.ReadFile(filepath.Join(dir, "setup.key"))
	if err != nil {
		t.Fatal(err)
	}
	pw := "example-password-only"
	h.call("/api/setup", map[string]string{"password": pw, "key": string(setupKey)}, 200)
	n := catalog.Node{Name: "Local", Type: "socks5", Server: "test.example.invalid", Port: 1080}
	id := h.action("nodes/save", Request{Node: n}, 200)["id"].(string)
	share := func() string {
		return "/s/" + h.action("nodes/share", Request{ID: id, Name: "client"}, 200)["token"].(string)
	}
	a, b := share(), share()
	d := h.st.read()
	if len(d.Subs) != 1 || d.Subs[0].Current != 1 || len(d.Devices) != 2 {
		t.Fatal("sharing created a duplicate release")
	}
	orig := h.call(a, nil, 200)
	n.ID = id
	n.Server = "edited.example.invalid"
	h.action("nodes/save", Request{Node: n}, 200)
	h.action("nodes/share", Request{ID: id, Name: "client"}, 400)
	if !bytes.Equal(orig, h.call(a, nil, 200)) {
		t.Fatal("sharing overwrote an existing release")
	}
	h.action("devices/revoke", Request{ID: d.Devices[0].ID}, 200)
	h.call(b, nil, 404)
	backup := h.call("/api/backup", nil, 200)
	source := filepath.Join(root, "backup.db")
	if err = os.WriteFile(source, backup, 0600); err != nil {
		t.Fatal(err)
	}
	if err = Restore(source, key, dir, false); err == nil {
		t.Fatal("overwrote existing directory")
	}
	failDir := filepath.Join(root, "failed")
	wrong := filepath.Join(root, "wrong.key")
	if _, err = SecretFile(wrong, true); err != nil {
		t.Fatal(err)
	}
	if err = Restore(source, wrong, failDir, true); err == nil {
		t.Fatal("accepted wrong key")
	}
	if _, err = os.Stat(failDir); !os.IsNotExist(err) {
		t.Fatal("partial restore left behind")
	}
	for _, keep := range []bool{false, true} {
		dest := filepath.Join(t.TempDir(), "new")
		if err = Restore(source, key, dest, keep); err != nil {
			t.Fatal(err)
		}
		st, err := NewStore(Options{Dir: dest, KeyFile: key})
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
		test := harness{t, st, server.Client(), server}
		test.call("/api/state", nil, 401)
		test.call("/api/login", map[string]string{"password": pw}, 200)
		test.call(b, nil, 404)
		if keep {
			if !bytes.Equal(orig, test.call(a, nil, 200)) {
				t.Fatal("pinned release changed after restore")
			}
		} else {
			test.call(a, nil, 404)
		}
		if st.read().Nodes[0].Server != n.Server {
			t.Fatal("lost draft")
		}
	}
}
