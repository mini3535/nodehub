package panel

import (
	"database/sql"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"nodehub/internal/catalog"
)

// UserSpec is also the allowlist of fields accepted by users/save. The
// credential and session generation never come from the browser.
type UserSpec struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Subs     []string `json:"subs"`
	Limit    int      `json:"limit"`
	Expires  int64    `json:"expires"`
	Disabled bool     `json:"disabled"`
}
type User struct {
	UserSpec
	Password   string `json:"password,omitempty"`
	Generation string `json:"generation,omitempty"`
}

func (d *Data) user(id string) *User {
	for i := range d.Users {
		if d.Users[i].ID == id {
			return &d.Users[i]
		}
	}
	return nil
}
func (u *User) enabled() bool {
	return u != nil && !u.Disabled && (u.Expires == 0 || time.Now().Unix() < u.Expires)
}
func (u *User) permits(id string) bool { return u.enabled() && slices.Contains(u.Subs, id) }
func (d *Data) allowed(dev Device) bool {
	return dev.valid() && (dev.UserID == "" || d.user(dev.UserID).permits(dev.SubID))
}
func (d *Data) revokeUser(id string, allowed []string) {
	for i := range d.Devices {
		v := &d.Devices[i]
		if v.UserID == id && !slices.Contains(allowed, v.SubID) {
			v.Revoked = true
			v.Digest = ""
		}
	}
}

var userName = regexp.MustCompile(`^[\p{L}\p{N}_.-]{2,32}$`)

func (d *Data) saveUser(spec UserSpec, password string) (string, error) {
	spec.Name = strings.TrimSpace(spec.Name)
	if !userName.MatchString(spec.Name) || strings.EqualFold(spec.Name, "admin") || spec.Name == "管理员" {
		return "", bad("请使用 2–32 位字母、汉字、数字、点、下划线或短横线，避开管理员名称")
	}
	if len(spec.Subs) > 100 || !unique(spec.Subs) {
		return "", bad("订阅授权无效")
	}
	if spec.Subs == nil {
		spec.Subs = []string{}
	}
	for _, id := range spec.Subs {
		if d.sub(id) == nil {
			return "", bad("订阅已移除，请刷新")
		}
	}
	if spec.Limit < 1 || spec.Limit > 20 {
		return "", bad("设备上限应为 1–20 台")
	}
	if spec.Expires != 0 && (spec.Expires <= time.Now().Unix() || spec.Expires > 253402300799) {
		return "", bad("请选择未来的到期时间或长期有效")
	}
	for _, o := range d.Users {
		if o.ID != spec.ID && strings.EqualFold(o.Name, spec.Name) {
			return "", bad("用户名已被使用")
		}
	}
	if (spec.ID == "" || password != "") && !validPassword(password) {
		return "", bad("密码至少需要 12 个字符，最多 256 字节")
	}
	u := d.user(spec.ID)
	if spec.ID == "" {
		if len(d.Users) >= 200 {
			return "", bad("最多 200 个订阅用户")
		}
		spec.ID = catalog.ID()
		d.Users = append(d.Users, User{})
		u = &d.Users[len(d.Users)-1]
	} else if u == nil {
		return "", bad("用户不存在")
	}
	// Removed permissions never revive when a user is enabled or reassigned.
	if spec.Disabled || !u.enabled() {
		d.revokeUser(spec.ID, nil)
	} else {
		d.revokeUser(spec.ID, spec.Subs)
	}
	active := 0
	for i := range d.Devices {
		v := &d.Devices[i]
		if v.UserID != spec.ID || !v.valid() {
			continue
		}
		if spec.Expires > 0 && (v.Expires == 0 || v.Expires > spec.Expires) {
			v.Expires = spec.Expires
		}
		active++
	}
	if active > spec.Limit {
		return "", bad("有效设备超过新上限，请先撤销部分链接")
	}
	if password != "" {
		u.Password = passwordHash(password, random32())
	}
	u.UserSpec = spec
	u.Generation = catalog.ID()
	d.event("保存用户", spec.Name)
	return spec.ID, nil
}
func (d *Data) removeUser(id string) error {
	u := d.user(id)
	if u == nil {
		return bad("用户不存在")
	}
	d.event("删除用户", u.Name)
	d.Users = slices.DeleteFunc(d.Users, func(u User) bool { return u.ID == id })
	d.Devices = slices.DeleteFunc(d.Devices, func(v Device) bool { return v.UserID == id })
	return nil
}
func (d *Data) deviceExpiry(userID, subID, except string, expires int64) (int64, error) {
	if expires != 0 && (expires <= time.Now().Unix() || expires > 253402300799) {
		return 0, bad("到期时间必须晚于当前时间")
	}
	if userID == "" {
		return expires, nil
	}
	u := d.user(userID)
	if !u.permits(subID) {
		return 0, bad("用户已停用、到期或没有此订阅的权限")
	}
	count := 0
	for _, v := range d.Devices {
		if v.ID != except && v.UserID == userID && v.valid() {
			count++
		}
	}
	if count >= u.Limit {
		return 0, bad("设备已达上限，请先撤销旧链接")
	}
	if u.Expires > 0 && (expires == 0 || expires > u.Expires) {
		expires = u.Expires
	}
	return expires, nil
}

// Only the published name/format and this user's devices are visible here.
// No draft contents, global device list, events or server data are returned.
type publicSub struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Format  string `json:"format"`
	Version int    `json:"version"`
}

func (d *Data) portal(u *User) map[string]any {
	subs := []publicSub{}
	devices := []Device{}
	for _, sub := range d.Subs {
		if sub.Current < 1 || !slices.Contains(u.Subs, sub.ID) {
			continue
		}
		for _, rel := range d.Releases {
			if rel.SubID == sub.ID && rel.Version == sub.Current {
				subs = append(subs, publicSub{sub.ID, sub.Name, rel.Format, rel.Version})
				break
			}
		}
	}
	for _, v := range d.Devices {
		if v.UserID == u.ID && v.valid() && slices.Contains(u.Subs, v.SubID) {
			v.Digest = ""
			devices = append(devices, v)
		}
	}
	return map[string]any{"name": u.Name, "limit": u.Limit, "expires": u.Expires, "publicUrl": d.PublicURL, "subs": subs, "devices": devices}
}
func (s *Site) member(w http.ResponseWriter, r *http.Request, op string, login loginSession) {
	if op == "me" && r.Method == "GET" {
		d := s.store.read()
		u := d.user(login.UserID)
		if !login.matches(u) {
			reject(w, 401, "请重新登录")
			return
		}
		respond(w, 200, d.portal(u))
		return
	}
	if r.Method != "POST" || (op != "me/issue" && op != "me/revoke" && op != "me/renew") {
		reject(w, 403, "仅管理员可访问此功能")
		return
	}
	var in struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Expires int64  `json:"expires"`
	}
	if !body(w, r, &in, 2048) {
		return
	}
	result := map[string]any{"ok": true}
	// These actions always resolve the session and the referenced resource
	// inside the same transaction, without accepting a user ID or catalog revision.
	err := s.store.write(0, func(d *Data, tx *sql.Tx) error {
		u := d.user(login.UserID)
		if !login.matches(u) {
			return bad("权限已变更，请重新登录")
		}
		if op == "me/issue" {
			if !u.permits(in.ID) {
				return bad("未分配该订阅")
			}
			token, err := d.issue(in.ID, in.Name, in.Expires, u.ID)
			result["token"] = token
			return err
		}
		dev := d.device(in.ID)
		if dev == nil || dev.UserID != u.ID || !d.allowed(*dev) {
			return bad("设备授权不可用")
		}
		if op == "me/revoke" {
			dev.Revoked = true
			dev.Digest = ""
			d.event("用户撤销链接", u.Name+" · "+dev.Name)
			return nil
		}
		return d.renew(dev, dev.Expires, result)
	})
	if err != nil {
		handleErr(w, err)
		return
	}
	respond(w, 200, result)
}
func (d *Data) renew(dev *Device, expires int64, result map[string]any) error {
	expires, err := d.deviceExpiry(dev.UserID, dev.SubID, dev.ID, expires)
	if err != nil {
		return err
	}
	token := newToken()
	dev.Digest = digest(token)
	dev.Created = time.Now().Unix()
	dev.Expires = expires
	dev.Revoked = false
	result["token"] = token
	d.event("重发链接", dev.Name)
	return nil
}
