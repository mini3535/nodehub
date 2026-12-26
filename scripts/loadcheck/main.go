// Command loadcheck runs a disposable, loopback-only smoke and resource test.
// It never reads an existing catalog or contacts a proxy endpoint.
package main

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}
func main() {
	binary := flag.String("bin", "./bin/nodehub", "NodeHub executable")
	idle := flag.Duration("idle", 5*time.Minute, "idle interval after all checks")
	flag.Parse()
	dir, err := os.MkdirTemp("", "nodehub-loadcheck-")
	must(err)
	defer os.RemoveAll(dir)
	exe, err := filepath.Abs(*binary)
	must(err)
	cmd := exec.Command(exe, "-data", dir, "-addr", "127.0.0.1:0")
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "TMPDIR=" + dir}
	if val := os.Getenv("GOMEMLIMIT"); val != "" {
		cmd.Env = append(cmd.Env, "GOMEMLIMIT="+val)
	}
	pipe, err := cmd.StderrPipe()
	must(err)
	must(cmd.Start())
	defer func() { _ = cmd.Process.Signal(os.Interrupt); _ = cmd.Wait() }()
	log := bufio.NewScanner(pipe)
	if !log.Scan() {
		panic("server failed to start")
	}
	_, base, ok := strings.Cut(log.Text(), " · ")
	if !ok || !strings.HasPrefix(base, "http://127.0.0.1:") {
		panic("unexpected startup: " + log.Text())
	}
	go io.Copy(io.Discard, pipe)
	jar, _ := cookiejar.New(nil)
	c := http.Client{Jar: jar, Timeout: 40 * time.Second, Transport: &http.Transport{}}
	type fields = map[string]any
	var rev int
	call := func(path string, payload fields) []byte {
		method := "GET"
		var body []byte
		if payload != nil {
			method = "POST"
			if rev != 0 {
				payload["rev"] = rev
			}
			body, err = json.Marshal(payload)
			must(err)
		}
		req, err := http.NewRequest(method, base+path, bytes.NewReader(body))
		must(err)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-NodeHub", "1")
		resp, err := c.Do(req)
		must(err)
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		must(err)
		if resp.StatusCode != 200 {
			panic(fmt.Sprintf("HTTP %d (%s)", resp.StatusCode, resp.Status))
		}
		return b
	}
	state := func() { var s struct{ Rev int }; must(json.Unmarshal(call("/api/state", nil), &s)); rev = s.Rev }
	report := func(stage string) {
		text, _ := os.ReadFile(fmt.Sprintf("/proc/%d/status", cmd.Process.Pid))
		fmt.Print(stage, "  ")
		for line := range strings.SplitSeq(string(text), "\n") {
			if strings.HasPrefix(line, "VmRSS:") || strings.HasPrefix(line, "VmHWM:") {
				fmt.Print(strings.Join(strings.Fields(line), " "), "  ")
			}
		}
		fmt.Println()
	}
	fmt.Printf("%s/%s, CPUs=%d, GOMEMLIMIT=%q\n", runtime.GOOS, runtime.GOARCH, runtime.NumCPU(), os.Getenv("GOMEMLIMIT"))
	report("before setup")
	call("/api/setup", fields{"password": rand.Text()})
	state()
	var text strings.Builder
	for i := 1; i <= 1000; i++ {
		fmt.Fprintf(&text, "vless://12345678-1234-4234-9234-%012d@n%d.example.invalid:443?security=tls&sni=n%d.example.invalid#Node-%04d\n", i, i, i, i)
	}
	t := time.Now()
	rows := []struct {
		Index  int
		Status string
	}{}
	must(json.Unmarshal(call("/api/import/preview", fields{"text": text.String()}), &rows))
	lines := []int{}
	for _, r := range rows {
		if r.Status != "ready" {
			panic("import preview failed")
		}
		lines = append(lines, r.Index)
	}
	if len(lines) != 1000 {
		panic("import count mismatch")
	}
	call("/api/import/apply", fields{"text": text.String(), "indices": lines})
	fmt.Println("import preview + apply:", time.Since(t))
	state()
	report("imported")
	ids := []string{}
	for i := 0; i < 10; i++ {
		format := "full"
		if i%2 == 1 {
			format = "provider"
		}
		var out struct{ ID string }
		must(json.Unmarshal(call("/api/subs/save", fields{"sub": fields{"name": fmt.Sprintf("Group %d", i), "scope": "all", "format": format, "policyId": "select"}}), &out))
		ids = append(ids, out.ID)
		state()
	}
	t = time.Now()
	var previews []struct{ Count int }
	must(json.Unmarshal(call("/api/subs/preview", fields{"ids": ids}), &previews))
	if len(previews) != 10 {
		panic("preview count mismatch")
	}
	for _, p := range previews {
		if p.Count != 1000 {
			panic("empty preview")
		}
	}
	fmt.Println("10 previews:", time.Since(t))
	report("previewed")
	t = time.Now()
	call("/api/subs/publish", fields{"ids": ids})
	fmt.Println("10 publishes, 1 transaction:", time.Since(t))
	report("published")
	for i, id := range ids {
		state()
		var link struct{ Token string }
		must(json.Unmarshal(call("/api/devices/issue", fields{"id": id, "name": "tester"}), &link))
		out := call("/s/"+link.Token, nil)
		if bytes.Count(out, []byte("server: ")) != 1000 || bytes.Contains(out, []byte("proxy-groups:")) != (i%2 == 0) {
			panic("download mismatch")
		}
	}
	report("10 downloads verified")
	state()
	t = time.Now()
	for _, format := range []string{"full", "provider", "links", "base64", "singbox"} {
		req := fields{"text": text.String(), "sub": fields{"format": format, "policyId": "select"}}
		var result struct {
			Count, New, Invalid int
			Data                string
		}
		must(json.Unmarshal(call("/api/convert/preview", req), &result))
		if result.Count != 1000 || result.New != 0 || result.Invalid != 0 || strings.Contains(result.Data, "12345678-1234-") {
			panic("conversion preview mismatch")
		}
		masked := result.Data
		must(json.Unmarshal(call("/api/convert/export", req), &result))
		if result.Count != 1000 || result.New != 0 || result.Invalid != 0 || result.Data == masked || len(result.Data) == 0 {
			panic("conversion export mismatch")
		}
	}
	fmt.Println("5 conversion previews + exports:", time.Since(t))
	report("converted")
	time.Sleep(*idle)
	report("after " + idle.String() + " idle")
}
