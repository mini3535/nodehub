package probe

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCounters(t *testing.T) {
	a, err := parseTicks("cpu 10 0 30 40 20 0 0 0 20 0\ncpu0 1")
	if err != nil || a.total != 100 || a.idle != 60 {
		t.Fatal(a, err)
	}
	b, _ := parseTicks("cpu 20 0 50 100 30 0 0 0 22 0")
	cpu, e := utilization(a, b)
	if e != nil || cpu != 30 {
		t.Fatal(cpu, e)
	}
	if _, e = utilization(b, a); e == nil {
		t.Fatal("reset accepted")
	}
	used, total, err := memory("MemAvailable: 20 kB\nMemTotal:    110 kB\nCached: 50 kB")
	if err != nil || used != 90*1024 || total != 110*1024 {
		t.Fatal(used, total, err)
	}
	if _, _, e = memory("MemTotal: 123 kB"); e == nil {
		t.Fatal("invalid memory accepted")
	}
}
func TestReporter(t *testing.T) {
	key := strings.Repeat("a", 43)
	sample := Sample{CPU: 31.2, MemoryUsed: 25, MemoryTotal: 100, DiskUsed: 20, DiskTotal: 200, Uptime: 1234}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/probes/report" || r.Header.Get("Authorization") != "Bearer "+key || r.Header.Get("X-NodeHub") != "1" || r.Method != "POST" || r.URL.RawQuery != "" {
			t.Error("report request")
		}
		var m Sample
		if json.NewDecoder(r.Body).Decode(&m) != nil || m != sample {
			t.Error("sample")
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer ts.Close()
	file := filepath.Join(t.TempDir(), "probe.json")
	cfg := Config{URL: ts.URL, Token: key}
	save := func() {
		raw, _ := json.Marshal(cfg)
		if err := os.WriteFile(file, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	save()
	if _, e := readConfig(file); e == nil {
		t.Fatal("implicit cleartext")
	}
	cfg.AllowHTTP = true
	save()
	loaded, e := readConfig(file)
	if e != nil {
		t.Fatal(e)
	}
	if e = send(context.Background(), ts.Client(), loaded, sample); e != nil {
		t.Fatal(e)
	}
	for _, u := range []string{"https://u:p@panel.example.invalid", "https://host.example.invalid/?key=value", "file:///tmp", "https://host.example.invalid/instead"} {
		cfg.URL = u
		save()
		if _, e := readConfig(file); e == nil {
			t.Fatal(u)
		}
	}
}
