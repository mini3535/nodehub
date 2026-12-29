package panel

import (
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

const sessionName = "nodehub_session"
const ttl = 12 * time.Hour

type throttle struct {
	start    time.Time
	attempts int
}
type loginSession struct {
	Expires    time.Time
	UserID     string // empty for the administrator
	Generation string
}

// account identifies the signed-in account, never a credential. The UI sends
// it back to avoid acting under a different login after another tab switches.
func (login loginSession) account() string {
	if login.UserID == "" {
		return "admin"
	}
	return login.UserID
}
func (login loginSession) matches(u *User) bool {
	return u.enabled() && login.UserID == u.ID && login.Generation == u.Generation && time.Now().Before(login.Expires)
}

type auth struct {
	mu       sync.Mutex
	tokens   map[string]loginSession
	limits   map[string]throttle
	setupKey string
}

func newAuth(s *Store) (*auth, error) {
	a := &auth{tokens: map[string]loginSession{}, limits: map[string]throttle{}}
	if s.data.Password == "" && s.opt.RemoteSetup && !s.opt.Demo {
		key, err := SecretFile(filepath.Join(s.opt.Dir, "setup.key"), true)
		if err != nil {
			return nil, err
		}
		if len(key) < 32 {
			return nil, bad("初始化密钥文件不完整")
		}
		a.setupKey = key
	}
	return a, nil
}
func passwordHash(password string, salt []byte) string {
	sum := argon2.IDKey([]byte(password), salt, 2, 32*1024, 1, 32)
	return "argon2id-v1$" + base64.RawStdEncoding.EncodeToString(salt) + "$" + base64.RawStdEncoding.EncodeToString(sum)
}
func passwordOK(stored, password string) bool {
	parts := strings.Split(stored, "$")
	if len(parts) != 3 || len(password) > 256 {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[1])
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(passwordHash(password, salt)), []byte(stored)) == 1
}
func validPassword(pw string) bool {
	return utf8.RuneCountInString(pw) >= 12 && len(pw) <= 256 && strings.TrimSpace(pw) != ""
}
func newToken() string { return base64.RawURLEncoding.EncodeToString(random32()) }
func (s *Site) identity(r *http.Request) (loginSession, bool) {
	if s.store.opt.Demo {
		return loginSession{}, true
	}
	c, err := r.Cookie(sessionName)
	if err != nil {
		return loginSession{}, false
	}
	s.auth.mu.Lock()
	login := s.auth.tokens[digest(c.Value)]
	s.auth.mu.Unlock()
	if !time.Now().Before(login.Expires) {
		return loginSession{}, false
	}
	if login.UserID != "" {
		d := s.store.read()
		if !login.matches(d.user(login.UserID)) {
			return loginSession{}, false
		}
	}
	return login, true
}
func (s *Site) authed(r *http.Request) bool {
	login, ok := s.identity(r)
	return ok && login.UserID == ""
}
func (s *Site) session(w http.ResponseWriter, r *http.Request) {
	login, ok := s.identity(r)
	role, account := "", ""
	if ok {
		account = login.account()
		role = "admin"
		if login.UserID != "" {
			role = "member"
		}
	}
	d := s.store.read()
	respond(w, 200, map[string]any{"demo": s.store.opt.Demo, "version": Version, "initialized": s.store.opt.Demo || d.Password != "", "authenticated": ok, "role": role, "account": account, "requiresKey": s.store.opt.RemoteSetup && d.Password == "" && !s.store.opt.Demo})
}
func (s *Site) setCookie(w http.ResponseWriter, token string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: sessionName, Value: token, Path: "/api/", HttpOnly: true, Secure: s.store.opt.Secure, SameSite: http.SameSiteStrictMode, MaxAge: maxAge})
}
func (s *Site) authAction(w http.ResponseWriter, r *http.Request, op string) {
	if s.store.opt.Demo {
		reject(w, 403, "演示模式不支持账户设置")
		return
	}
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Current  string `json:"current"`
		Key      string `json:"key"`
	}
	if !body(w, r, &in, 4096) {
		return
	}
	a := s.auth
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	c, _ := r.Cookie(sessionName)
	sessionKey := ""
	if c != nil {
		sessionKey = digest(c.Value)
	}
	previous := a.tokens[sessionKey]
	if expected := r.Header.Get("X-NodeHub-Account"); (op == "logout" || op == "password") && expected != "" && previous.account() != expected {
		reject(w, 401, "登录账号已切换，请刷新页面")
		return
	}
	if op == "logout" {
		delete(a.tokens, sessionKey)
		if sessionKey != "" {
			s.sources.forgetOwner(sessionKey)
		}
		s.setCookie(w, "", -1)
		respond(w, 200, okResponse)
		return
	}
	login := loginSession{Expires: now.Add(ttl)}
	if op == "password" && !now.Before(previous.Expires) {
		reject(w, 401, "请先登录")
		return
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	for addr, entry := range a.limits {
		if now.Sub(entry.start) > time.Minute {
			delete(a.limits, addr)
		}
	}
	limit := a.limits[ip]
	if limit.attempts >= 8 || len(a.limits) > 2048 {
		w.Header().Set("Retry-After", "60")
		reject(w, 429, "尝试次数过多，请一分钟后重试")
		return
	}
	if limit.attempts == 0 {
		limit.start = now
	}
	limit.attempts++
	a.limits[ip] = limit
	state := s.store.read()
	if op == "password" && previous.UserID != "" {
		u := state.user(previous.UserID)
		if !previous.matches(u) {
			reject(w, 401, "请重新登录")
			return
		}
		if !passwordOK(u.Password, in.Current) {
			reject(w, 403, "当前密码不正确")
			return
		}
		if !validPassword(in.Password) {
			reject(w, 400, "密码至少需要 12 个字符，最多 256 字节")
			return
		}
		login.UserID = u.ID
		login.Generation = newToken()
		encoded := passwordHash(in.Password, random32())
		if err := s.store.write(state.Rev, func(d *Data, _ *sql.Tx) error {
			changed := d.user(login.UserID)
			changed.Password = encoded
			changed.Generation = login.Generation
			d.event("用户修改密码", changed.Name)
			return nil
		}); err != nil {
			handleErr(w, err)
			return
		}
	} else if op == "setup" || op == "password" {
		if op == "setup" {
			if state.Password != "" {
				reject(w, 409, "管理员已经初始化")
				return
			}
			if a.setupKey == "" && (!IsLocal(r.Host) || !IsLocal(r.RemoteAddr)) {
				reject(w, 403, "远程初始化需要使用 -setup-key 启动服务")
				return
			}
			if a.setupKey != "" && subtle.ConstantTimeCompare([]byte(a.setupKey), []byte(strings.TrimSpace(in.Key))) != 1 {
				reject(w, 403, "请核对数据目录里的初始化密钥")
				return
			}
		} else if !passwordOK(state.Password, in.Current) {
			reject(w, 403, "当前密码不正确")
			return
		}
		if !validPassword(in.Password) {
			reject(w, 400, "密码至少需要 12 个字符，最多 256 字节")
			return
		}
		encoded := passwordHash(in.Password, random32())
		err := s.store.write(state.Rev, func(d *Data, _ *sql.Tx) error {
			d.Password = encoded
			if op == "setup" {
				d.event("初始化", "管理员账户已创建")
			} else {
				d.event("账户安全", "修改登录密码，旧会话失效")
			}
			return nil
		})
		if err != nil {
			handleErr(w, err)
			return
		}
		for key, t := range a.tokens {
			if t.UserID == "" {
				delete(a.tokens, key)
			}
		}
		s.sources.forgetOwner("")
		if op == "setup" && a.setupKey != "" {
			a.setupKey = ""
			_ = os.Remove(filepath.Join(s.store.opt.Dir, "setup.key"))
		}
	} else {
		name := strings.TrimSpace(in.Username)
		encoded := state.Password
		valid := op == "login" && state.Password != ""
		if name != "" && !strings.EqualFold(name, "admin") {
			var user *User
			for i := range state.Users {
				if strings.EqualFold(name, state.Users[i].Name) {
					user = &state.Users[i]
					break
				}
			}
			if user != nil {
				encoded = user.Password
				login.UserID = user.ID
				login.Generation = user.Generation
			}
			valid = valid && user.enabled()
		}
		if !passwordOK(encoded, in.Password) || !valid {
			reject(w, 401, "账号或密码不正确，或账号已停用、到期")
			return
		}
	}
	delete(a.limits, ip)
	delete(a.tokens, sessionKey)
	if sessionKey != "" {
		s.sources.forgetOwner(sessionKey)
	}
	// Keep independent session limits. A member cannot displace the administrator.
	oldest := ""
	var earliest time.Time
	count, maximum := 0, 16
	if login.UserID != "" {
		maximum = 4
	}
	for key, t := range a.tokens {
		if !now.Before(t.Expires) || t.UserID != "" && !t.matches(state.user(t.UserID)) {
			delete(a.tokens, key)
			continue
		}
		if t.UserID != login.UserID {
			continue
		}
		count++
		if earliest.IsZero() || t.Expires.Before(earliest) {
			oldest = key
			earliest = t.Expires
		}
	}
	if count >= maximum {
		delete(a.tokens, oldest)
	}
	token := newToken()
	a.tokens[digest(token)] = login
	s.setCookie(w, token, int(ttl.Seconds()))
	respond(w, 200, okResponse)
}
