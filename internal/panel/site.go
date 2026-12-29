package panel

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"nodehub/internal/catalog"
)

type Site struct {
	store   *Store
	auth    *auth
	files   http.Handler
	sources *sourceStore
	// Public, process-local marker for matching the proxy to the local instance.
	instance string
}

func NewSite(s *Store, assets fs.FS) (*Site, error) {
	a, e := newAuth(s)
	if e != nil {
		return nil, e
	}
	return &Site{
		store: s, auth: a, files: http.FileServerFS(assets), sources: newSources(),
		instance: fmt.Sprintf("%x", random32()[:16]),
	}, nil
}
func (s *Store) read() Data { s.mu.RLock(); defer s.mu.RUnlock(); return s.data }

type bad string

func (e bad) Error() string { return string(e) }

var okResponse = map[string]bool{"ok": true}

func respond(w http.ResponseWriter, status int, obj any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(obj)
}
func reject(w http.ResponseWriter, status int, msg string) {
	respond(w, status, map[string]string{"error": msg})
}
func handleErr(w http.ResponseWriter, err error) {
	var invalid bad
	switch {
	case errors.Is(err, ErrConflict):
		reject(w, 409, err.Error())
	case errors.As(err, &invalid):
		reject(w, 400, invalid.Error())
	default:
		reject(w, 500, "保存或读取失败，请检查数据目录权限、空间及密钥")
	}
}
func body(w http.ResponseWriter, r *http.Request, dst any, limit int64) bool {
	if strings.TrimSpace(strings.SplitN(r.Header.Get("Content-Type"), ";", 2)[0]) != "application/json" {
		reject(w, 415, "请使用 JSON")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if dec.Decode(dst) != nil || dec.Decode(new(any)) != io.EOF {
		reject(w, 400, "请检查输入格式和大小")
		return false
	}
	return true
}
func IsLocal(host string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	return strings.EqualFold(host, "localhost") || net.ParseIP(host).IsLoopback()
}
func ValidPublicURL(raw string) bool {
	if raw == "" {
		return true
	}
	u, e := url.Parse(raw)
	if e != nil || !catalog.ValidHost(u.Hostname()) || strings.HasSuffix(u.Host, ":") || strings.Contains(raw, "#") {
		return false
	}
	if u.Port() != "" {
		p, err := strconv.Atoi(u.Port())
		if err != nil || p < 1 || p > 65535 {
			return false
		}
	}
	return len(raw) < 512 && u.User == nil && u.RawQuery == "" && u.Fragment == "" && u.Path == "" && !u.ForceQuery && (u.Scheme == "https" || u.Scheme == "http" && IsLocal(u.Host))
}
func (s *Site) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "private, no-store")
	h.Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; connect-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; object-src 'none'; base-uri 'none'; form-action 'self'")
	if s.store.opt.Demo && (!IsLocal(r.Host) || !IsLocal(r.RemoteAddr)) {
		http.Error(w, "Local demo only", 403)
		return
	}
	if r.Method != "GET" && r.Method != "HEAD" && r.Method != "POST" {
		http.Error(w, "Method not allowed", 405)
		return
	}
	if r.Method == "POST" {
		// Same-origin writes require a custom header. Proxies must preserve Host.
		origin := r.Header.Get("Origin")
		u, err := url.Parse(origin)
		if r.Header.Get("X-NodeHub") != "1" || r.Header.Get("Sec-Fetch-Site") == "cross-site" || origin != "" && (err != nil || !strings.EqualFold(u.Host, r.Host) || u.Scheme != "http" && u.Scheme != "https" || s.store.opt.Secure && u.Scheme != "https") {
			reject(w, 403, "来源校验失败。反向代理需保留原始 Host")
			return
		}
	}
	path := r.URL.Path
	if strings.HasPrefix(path, "/s/") && r.Method != "POST" {
		s.download(w, r, strings.TrimPrefix(path, "/s/"))
		return
	}
	if path == "/healthz" {
		h.Set("X-NodeHub-Version", Version)
		h.Set("X-NodeHub-Instance", s.instance)
		respond(w, 200, okResponse)
		return
	}
	if !strings.HasPrefix(path, "/api/") {
		if r.Method == "POST" || strings.Contains(path, "..") || path != "/" && (!strings.HasPrefix(path, "/assets/") || strings.HasSuffix(path, "/")) && path != "/mark.svg" && path != "/dependencies.txt" {
			http.NotFound(w, r)
			return
		}
		if strings.HasPrefix(path, "/assets/") {
			h.Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		s.files.ServeHTTP(w, r)
		return
	}
	op := strings.TrimPrefix(path, "/api/")
	if op == "session" && r.Method == "GET" {
		s.session(w, r)
		return
	}
	if r.Method == "POST" && (op == "setup" || op == "login" || op == "logout" || op == "password") {
		s.authAction(w, r, op)
		return
	}
	if r.Method == "POST" && op == "probes/report" {
		s.report(w, r)
		return
	}
	login, authenticated := s.identity(r)
	if !authenticated {
		reject(w, 401, "请先登录")
		return
	}
	if expected := r.Header.Get("X-NodeHub-Account"); expected != "" && expected != login.account() {
		reject(w, 401, "登录账号已切换，请刷新页面")
		return
	}
	if login.UserID != "" {
		s.member(w, r, op, login)
		return
	}
	if r.Method == "GET" {
		d := s.store.read()
		switch op {
		case "probes":
			points, err := s.store.samples(r.URL.Query().Get("id"))
			if err != nil {
				handleErr(w, err)
				return
			}
			respond(w, 200, map[string]any{"points": points, "now": time.Now().Unix(), "offlineAfter": probeOffline})
		case "diagnostics":
			respond(w, 200, d.diagnose())
		case "state":
			respond(w, 200, d.redacted())
		case "node":
			n := d.node(r.URL.Query().Get("id"))
			if n == nil {
				reject(w, 404, "节点不存在")
				return
			}
			respond(w, 200, n)
		case "backup":
			if s.store.opt.Demo {
				reject(w, 403, "演示模式不保存备份")
				return
			}
			h.Set("Content-Disposition", `attachment; filename="nodehub-backup.db"`)
			h.Set("Content-Type", "application/octet-stream")
			if err := s.store.backup(w); err != nil {
				handleErr(w, err)
			}
		default:
			http.NotFound(w, r)
		}
		return
	}
	if r.Method != "POST" {
		reject(w, 405, "不支持此操作")
		return
	}
	var in Request
	if !body(w, r, &in, 5<<20) {
		return
	}
	d := s.store.read()
	if op == "convert/forget" {
		_, _ = s.sources.access(s.sourceOwner(r), in.Ticket, true)
		respond(w, 200, okResponse)
		return
	}
	if in.Rev != d.Rev {
		handleErr(w, ErrConflict)
		return
	}
	if in.Ticket != "" && (op == "convert/preview" || op == "convert/export" || op == "convert/issue") {
		if in.Text != "" || len(in.IDs) != 0 {
			reject(w, 400, "只能使用一种输入来源")
			return
		}
		sources, err := s.sources.access(s.sourceOwner(r), in.Ticket, false)
		if err != nil {
			handleErr(w, err)
			return
		}
		in.sources = sources
	}
	switch op {
	case "convert/read":
		sources, err := s.sources.read(r.Context(), in.Text, in.Indices)
		if err != nil {
			handleErr(w, err)
			return
		}
		if !s.authed(r) {
			reject(w, 401, "请先登录")
			return
		}
		key := s.sources.remember(s.sourceOwner(r), sources)
		respond(w, 200, map[string]string{"ticket": key})
	case "import/preview":
		rows, err := catalog.ParseEntries(in.Text, d.Nodes, in.Rename)
		if err != nil {
			reject(w, 400, err.Error())
			return
		}
		respond(w, 200, rows)
	case "convert/preview", "convert/export":
		report, _, err := d.convert(in, op == "convert/preview")
		if err != nil {
			handleErr(w, err)
			return
		}
		respond(w, 200, report)
	case "chains/preview", "chains/export":
		sub := catalog.Subscription{Scope: "chains", Chains: []string{in.ID}, Format: in.Sub.Format, PolicyID: in.Sub.PolicyID}
		snap, err := d.build(sub, op == "chains/preview")
		if err != nil {
			reject(w, 400, err.Error())
			return
		}
		respond(w, 200, map[string]any{"data": snap.Data, "warnings": d.warnings(sub)})
	case "subs/preview":
		result, err := s.store.preview(in)
		if err != nil {
			handleErr(w, err)
			return
		}
		respond(w, 200, result)
	default:
		result, err := s.store.action(op, in)
		if err != nil {
			handleErr(w, err)
			return
		}
		respond(w, 200, result)
	}
}
func (s *Site) download(w http.ResponseWriter, r *http.Request, token string) {
	if len(token) != 43 {
		http.NotFound(w, r)
		return
	}
	key := digest(token)
	st := s.store
	st.mu.RLock()
	for _, device := range st.data.Devices {
		if device.Digest != key || !st.data.allowed(device) {
			continue
		}
		sub := st.data.sub(device.SubID)
		if sub == nil || sub.Current < 1 {
			break
		}
		version := sub.Current
		snap, err := st.snapshot(st.db, sub.ID, version)
		// The immutable response no longer depends on the live catalog. A slow
		// recipient must not delay unrelated edits, including device revocation.
		st.mu.RUnlock()
		if err != nil {
			http.Error(w, "Unavailable", 503)
			return
		}
		h := w.Header()
		ext, mime := catalog.FileType(snap.Format)
		if ext == "" {
			http.Error(w, "Unavailable", 503)
			return
		}
		h.Set("Content-Type", mime+"; charset=utf-8")
		h.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="nodehub-%s.%s"`, snap.Format, ext))
		h.Set("Content-Length", strconv.Itoa(len(snap.Data)))
		h.Set("X-Subscription-Version", strconv.Itoa(version))
		h.Set("Profile-Update-Interval", "12")
		if r.Method == "GET" {
			_, _ = io.WriteString(w, snap.Data)
		}
		return
	}
	st.mu.RUnlock()
	http.NotFound(w, r)
}
