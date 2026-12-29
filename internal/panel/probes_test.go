package panel

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"nodehub/internal/catalog"
	"nodehub/internal/probe"
)

func (h *harness) report(key string, m any, want int) {
	h.t.Helper()
	body, _ := json.Marshal(m)
	req, _ := http.NewRequest("POST", h.ts.URL+"/api/probes/report", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-NodeHub", "1")
	res, e := h.visitor().client.Do(req)
	if e != nil {
		h.t.Fatal(e)
	}
	res.Body.Close()
	if res.StatusCode != want {
		h.t.Fatalf("report %d, want %d", res.StatusCode, want)
	}
}
func TestProbeLifecycle(t *testing.T) {
	dir := t.TempDir()
	h := setup(t, dir, false)
	h.init()
	id := h.action("servers/save", Request{Server: catalog.Server{Name: "server", Host: "test.example.invalid"}}, 200)["id"].(string)
	key := h.action("probes/issue", Request{ID: id}, 200)["probeToken"].(string)
	h.action("probes/issue", Request{ID: id}, 400)
	h.visitor().call("/api/probes", nil, 401)
	h.action("servers/save", Request{Server: catalog.Server{Name: "changed", Host: "different.example.invalid", ID: id}}, 400)
	state := h.call("/api/state", nil, 200)
	if bytes.Contains(state, []byte(key)) || bytes.Contains(state, []byte(digest(key))) {
		t.Fatal("exposed probe key")
	}
	rev := h.st.read().Rev
	m := probe.Sample{CPU: 50, MemoryUsed: 10, MemoryTotal: 50, DiskUsed: 1000, DiskTotal: 1200, Uptime: 24567}
	h.report(newToken(), m, 401)
	h.report(key, map[string]int{"cpu": 30}, 400)
	bad := m
	bad.DiskUsed = 2000
	h.report(key, bad, 400)
	start := time.Now().Unix() - 7500
	for i := 0; i < probeHistory+3; i++ {
		if err := h.st.record(digest(key), m, start+int64(i)*30); err != nil {
			t.Fatal(err)
		}
	}
	h.report(key, m, 200)
	h.report(key, m, 429)
	if rev != h.st.read().Rev || !bytes.Equal(state, h.call("/api/state", nil, 200)) {
		t.Fatal("heartbeat changed catalog")
	}
	if got, e := h.st.samples(id); e != nil || len(got) != probeHistory || got[0].At != start+120 || got[len(got)-1].Sample != m {
		t.Fatal("history", e)
	}
	if got, e := h.st.samples(""); e != nil || len(got) != 1 || got[0].ServerID != id {
		t.Fatal("latest sample", e)
	}
	disk := h.call("/api/backup", nil, 200)
	if bytes.Contains(disk, []byte(key)) || bytes.Contains(disk, []byte("memoryUsed")) {
		t.Fatal("unsealed probe data")
	}
	backup := filepath.Join(t.TempDir(), "backup.db")
	if e := os.WriteFile(backup, disk, 0600); e != nil {
		t.Fatal(e)
	}
	target := filepath.Join(t.TempDir(), "copy")
	master := filepath.Join(dir, "master.key")
	if e := Restore(backup, master, target, true); e != nil {
		t.Fatal(e)
	}
	restored, e := NewStore(Options{Dir: target, KeyFile: master})
	if e != nil {
		t.Fatal(e)
	}
	defer restored.Close()
	if len(restored.read().Probes) != 0 {
		t.Fatal("retained probe key")
	}
	if points, e := restored.samples(""); e != nil || len(points) != 0 {
		t.Fatal("retained history")
	}
	next := h.action("probes/rotate", Request{ID: id}, 200)["probeToken"].(string)
	h.report(key, m, 401)
	h.report(next, m, 200)
	h.action("probes/revoke", Request{ID: id}, 200)
	h.report(next, m, 401)
	key = h.action("probes/issue", Request{ID: id}, 200)["probeToken"].(string)
	h.report(key, m, 200)
	h.action("servers/delete", Request{ID: id}, 200)
	h.report(key, m, 401)
	if got, e := h.st.samples(id); e != nil || len(got) != 0 {
		t.Fatal("orphan sample")
	}
}
