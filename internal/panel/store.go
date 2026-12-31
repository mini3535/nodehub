// Package panel contains the self-hosted control plane. A write commits an
// encrypted catalog and any changed releases in the same SQLite transaction.
package panel

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	_ "modernc.org/sqlite"
	"nodehub/internal/catalog"
)

const Version = "0.1.14"
const retained = 10

type Options struct {
	Dir         string
	KeyFile     string
	PublicURL   string
	Secure      bool
	RemoteSetup bool
	Demo        bool
	Sample      []byte
}

type Device struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	SubID   string `json:"subId"`
	UserID  string `json:"userId,omitempty"`
	Digest  string `json:"digest,omitempty"`
	Created int64  `json:"created"`
	Expires int64  `json:"expires"`
	Revoked bool   `json:"revoked"`
}

func (d Device) valid() bool { return !d.Revoked && (d.Expires == 0 || d.Expires > time.Now().Unix()) }

type Event struct {
	Time   int64  `json:"time"`
	Action string `json:"action"`
	Detail string `json:"detail"`
}
type Release struct {
	SubID   string `json:"subId"`
	Version int    `json:"version"`
	Time    int64  `json:"time"`
	Count   int    `json:"count"`
	Format  string `json:"format"`
	Chains  bool   `json:"chains,omitempty"`
}
type Data struct {
	Rev       int64                  `json:"rev"`
	Password  string                 `json:"password,omitempty"`
	PublicURL string                 `json:"publicUrl"`
	Nodes     []catalog.Node         `json:"nodes"`
	Groups    []catalog.Group        `json:"groups"`
	Servers   []catalog.Server       `json:"servers"`
	Chains    []catalog.Chain        `json:"chains"`
	Subs      []catalog.Subscription `json:"subs"`
	Policies  []catalog.Policy       `json:"policies"`
	Probes    []Probe                `json:"probes"`
	Users     []User                 `json:"users"`
	Devices   []Device               `json:"devices"`
	Events    []Event                `json:"events"`
	Releases  []Release              `json:"releases"`
}

func fresh() Data {
	return Data{Rev: 1, Nodes: []catalog.Node{}, Groups: []catalog.Group{}, Servers: []catalog.Server{}, Subs: []catalog.Subscription{}, Devices: []Device{}, Events: []Event{}, Releases: []Release{}, Policies: catalog.DefaultPolicies()}
}
func (d *Data) event(action, detail string) {
	d.Events = append([]Event{{time.Now().Unix(), action, detail}}, d.Events...)
	if len(d.Events) > 150 {
		d.Events = d.Events[:150]
	}
}
func (d *Data) sub(id string) *catalog.Subscription {
	for i := range d.Subs {
		if d.Subs[i].ID == id {
			return &d.Subs[i]
		}
	}
	return nil
}
func (d *Data) device(id string) *Device {
	for i := range d.Devices {
		if d.Devices[i].ID == id {
			return &d.Devices[i]
		}
	}
	return nil
}
func (d *Data) node(id string) *catalog.Node {
	for i := range d.Nodes {
		if d.Nodes[i].ID == id {
			return &d.Nodes[i]
		}
	}
	return nil
}
func (d *Data) redacted() Data {
	out := *d
	out.Password = ""
	if out.Chains == nil {
		out.Chains = []catalog.Chain{}
	}
	out.Nodes = make([]catalog.Node, len(d.Nodes))
	for i, n := range d.Nodes {
		out.Nodes[i] = n.Public()
	}
	out.Probes = append([]Probe{}, d.Probes...)
	for i := range out.Probes {
		out.Probes[i].Digest = ""
	}
	out.Users = append([]User{}, d.Users...)
	for i := range out.Users {
		out.Users[i].Password = ""
		out.Users[i].Generation = ""
	}
	out.Devices = slices.Clone(d.Devices)
	for i := range out.Devices {
		out.Devices[i].Digest = ""
	}
	return out
}

type Store struct {
	mu   sync.RWMutex
	db   *sql.DB
	key  cipher.AEAD
	data Data
	opt  Options
	lock *os.File
}

func digest(token string) string { x := sha256.Sum256([]byte(token)); return hex.EncodeToString(x[:]) }
func SecretFile(path string, create bool) (string, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) && create {
		secret := base64.RawURLEncoding.EncodeToString(random32())
		f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			return "", e
		}
		_, e = f.WriteString(secret + "\n")
		if e == nil {
			e = f.Sync()
		}
		closeErr := f.Close()
		return secret, errors.Join(e, closeErr)
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(raw)), nil
}
func random32() []byte { b := make([]byte, 32); rand.Read(b); return b }
func NewStore(opt Options) (*Store, error) {
	st := &Store{opt: opt}
	ok := false
	defer func() {
		if !ok {
			st.Close()
		}
	}()
	key := random32()
	dsn := ":memory:"
	if !opt.Demo {
		dir, err := filepath.Abs(opt.Dir)
		if err != nil {
			return nil, err
		}
		opt.Dir = dir
		st.opt.Dir = dir
		if err = os.MkdirAll(dir, 0700); err != nil {
			return nil, err
		}
		lock, err := os.OpenFile(filepath.Join(dir, "nodehub.lock"), os.O_CREATE|os.O_RDWR, 0600)
		if err != nil {
			return nil, err
		}
		st.lock = lock
		if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			return nil, errors.New("数据目录已被占用，单个目录只允许一个实例")
		}
		dbpath := filepath.Join(dir, "nodehub.db")
		_, statErr := os.Stat(dbpath)
		isNew := errors.Is(statErr, os.ErrNotExist)
		keyPath := opt.KeyFile
		if keyPath == "" {
			keyPath = filepath.Join(dir, "master.key")
		}
		txt, err := SecretFile(keyPath, isNew && opt.KeyFile == "")
		if err != nil {
			return nil, fmt.Errorf("请检查主密钥文件。已有数据库必须使用原密钥。%w", err)
		}
		key, err = base64.RawURLEncoding.DecodeString(txt)
		if err != nil || len(key) != 32 {
			return nil, errors.New("主密钥应为 32 字节的 Base64URL 无填充编码")
		}
		if isNew {
			f, e := os.OpenFile(dbpath, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
			if e != nil {
				return nil, e
			}
			if e = f.Close(); e != nil {
				return nil, e
			}
		}
		dsn = (&url.URL{Scheme: "file", Path: dbpath}).String()
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	st.key, err = cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	st.db, err = sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	st.db.SetMaxOpenConns(1)
	_, err = st.db.Exec(`PRAGMA busy_timeout=5000; PRAGMA journal_mode=WAL; PRAGMA synchronous=FULL;
 CREATE TABLE IF NOT EXISTS inventory(id INTEGER PRIMARY KEY CHECK(id=1), sealed BLOB NOT NULL);
 CREATE TABLE IF NOT EXISTS probe_samples(server TEXT NOT NULL, at INTEGER NOT NULL,sealed BLOB NOT NULL,PRIMARY KEY(server,at));
 CREATE TABLE IF NOT EXISTS releases(sub TEXT NOT NULL, version INTEGER NOT NULL, sealed BLOB NOT NULL, PRIMARY KEY(sub,version));`)
	if err != nil {
		return nil, err
	}
	var blob []byte
	err = st.db.QueryRow("SELECT sealed FROM inventory WHERE id=1").Scan(&blob)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		st.data = fresh()
		st.data.PublicURL = opt.PublicURL
		if err = st.write(0, func(d *Data, tx *sql.Tx) error {
			if opt.Demo {
				return st.seed(d, tx)
			}
			return nil
		}); err != nil {
			return nil, err
		}
	case err != nil:
		return nil, err
	default:
		if err = st.decode("inventory:v1", blob, &st.data); err != nil {
			return nil, err
		}
	}
	ok = true
	return st, nil
}
func (s *Store) Close() error {
	var e error
	if s.db != nil {
		e = s.db.Close()
	}
	if s.lock != nil {
		e = errors.Join(e, s.lock.Close())
	}
	return e
}
func (s *Store) encode(context string, v any) ([]byte, error) {
	plain, e := json.Marshal(v)
	if e != nil {
		return nil, e
	}
	return s.key.Seal(nil, nil, plain, []byte(context)), nil
}
func (s *Store) decode(context string, blob []byte, dst any) error {
	plain, e := s.key.Open(nil, nil, blob, []byte(context))
	if e != nil {
		return errors.New("解密失败，请核对原主密钥与数据库完整性")
	}
	return json.Unmarshal(plain, dst)
}

var ErrConflict = errors.New("数据已变更，请刷新后再操作")

// The catalog is immutable for concurrent readers. Copy before editing, swap
// only after the database commit. Revision 0 requires resolving all state inside the transaction.
func (s *Store) write(rev int64, change func(*Data, *sql.Tx) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if rev != 0 && s.data.Rev != rev {
		return ErrConflict
	}
	raw, err := json.Marshal(s.data)
	if err != nil {
		return err
	}
	var d Data
	if err = json.Unmarshal(raw, &d); err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = change(&d, tx); err != nil {
		return err
	}
	d.Rev++
	blob, err := s.encode("inventory:v1", &d)
	if err != nil {
		return err
	}
	if _, err = tx.Exec("INSERT OR REPLACE INTO inventory(id,sealed) VALUES(1,?)", blob); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	s.data = d
	return nil
}

type querier interface{ QueryRow(string, ...any) *sql.Row }

func (s *Store) snapshot(q querier, id string, v int) (catalog.Snapshot, error) {
	var snap catalog.Snapshot
	if v == 0 {
		return snap, nil
	}
	var blob []byte
	err := q.QueryRow("SELECT sealed FROM releases WHERE sub=? AND version=?", id, v).Scan(&blob)
	if err != nil {
		return snap, err
	}
	err = s.decode(fmt.Sprintf("release:%s:%d", id, v), blob, &snap)
	return snap, err
}
func (s *Store) publish(d *Data, tx *sql.Tx, sub *catalog.Subscription) error {
	snap, err := d.build(*sub, false)
	if err != nil {
		return bad(sub.Name + " · " + err.Error())
	}
	sub.Last++
	v := sub.Last
	blob, err := s.encode(fmt.Sprintf("release:%s:%d", sub.ID, v), &snap)
	if err != nil {
		return err
	}
	if _, err = tx.Exec("INSERT INTO releases(sub,version,sealed) VALUES(?,?,?)", sub.ID, v, blob); err != nil {
		return err
	}
	sub.Current = v
	if _, err = tx.Exec("DELETE FROM releases WHERE sub=? AND version<=?", sub.ID, v-retained); err != nil {
		return err
	}
	d.Releases = slices.DeleteFunc(d.Releases, func(r Release) bool { return r.SubID == sub.ID && r.Version <= v-retained })
	d.Releases = append([]Release{{SubID: sub.ID, Version: v, Time: time.Now().Unix(), Count: len(snap.Members), Format: snap.Format, Chains: sub.Scope == "chains"}}, d.Releases...)
	unit := "节点"
	if sub.Scope == "chains" {
		unit = "链路"
	}
	d.event("发布订阅", fmt.Sprintf("%s · v%d · %d 个%s", sub.Name, v, len(snap.Members), unit))
	return nil
}
func (s *Store) seed(d *Data, tx *sql.Tx) error {
	rows, err := catalog.ParseImport(string(s.opt.Sample), nil)
	if err != nil {
		return err
	}
	d.Groups = []catalog.Group{{ID: "home", Name: "家庭网络"}, {ID: "work", Name: "工作设备"}, {ID: "away", Name: "移动设备"}}
	d.Servers = []catalog.Server{{ID: "tokyo", Name: "东京 · 示例主机", Host: "jp01.example.invalid", Note: "模拟资产"}, {ID: "hk", Name: "香港 · 示例主机", Host: "hk01.example.invalid", Note: "模拟资产"}}
	for i, r := range rows {
		if r.Status != "ready" {
			return errors.New(r.Message)
		}
		n := r.Node
		n.ID = catalog.ID()
		n.Source = "sample"
		if i < 6 {
			n.Groups = []string{"home"}
		} else if i < 13 {
			n.Groups = []string{"work"}
		} else {
			n.Groups = []string{"away"}
		}
		if i == 0 {
			n.ServerID = "hk"
		}
		if i == 1 {
			n.ServerID = "tokyo"
		}
		n.Tags = []string{[]string{"常用", "低延迟", "备用", "常用", "流媒体", "备用"}[i%6]}
		d.Nodes = append(d.Nodes, n)
	}
	if len(d.Nodes) >= 2 {
		d.Chains = []catalog.Chain{{ID: "example-route", Name: "示例链路", Nodes: []string{d.Nodes[0].ID, d.Nodes[1].ID}}}
	}
	d.Subs = []catalog.Subscription{{ID: "desktop", Name: "日常订阅", Format: "full", Scope: "all", PolicyID: "select", Groups: []string{}, Nodes: []string{}, Excluded: []string{}}, {ID: "router", Name: "家庭路由器", Format: "provider", Scope: "groups", Groups: []string{"home"}, Nodes: []string{}, Excluded: []string{}}}
	for i := range d.Subs {
		if err = s.publish(d, tx, &d.Subs[i]); err != nil {
			return err
		}
	}
	return nil
}

// Backup uses a consistent SQLite image with the catalog and versions still
// sealed. The separate master key is never included in an HTTP download.
func (s *Store) backup(w io.Writer) error {
	if s.opt.Demo {
		return errors.New("演示模式不保存备份")
	}
	dir, err := os.MkdirTemp(s.opt.Dir, ".backup-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "nodehub.db")
	s.mu.RLock()
	_, err = s.db.Exec("VACUUM INTO ?", path)
	s.mu.RUnlock()
	if err != nil {
		return err
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(w, f)
	return err
}

// Diagnostic details refer to catalog IDs. Fingerprints and option values
// stay local to the process.
type diagnostics struct {
	Invalid    map[string]string `json:"invalid"`
	Duplicates []string          `json:"duplicates"`
}

func (d Data) diagnose() diagnostics {
	result := diagnostics{Invalid: map[string]string{}, Duplicates: []string{}}
	seen := map[string]bool{}
	names := map[string]bool{}
	hosts := map[string]bool{}
	for _, v := range d.Servers {
		hosts[v.ID] = true
	}
	for _, n := range d.Nodes {
		if err := n.Check(); err != nil {
			result.Invalid[n.ID] = err.Error()
		} else if !d.groupsOK(n.Groups) || n.ServerID != "" && !hosts[n.ServerID] {
			result.Invalid[n.ID] = "来源主机或分组已移除"
		} else if names[n.Name] {
			result.Invalid[n.ID] = "节点重名"
		}
		names[n.Name] = true
		fp := n.Fingerprint()
		if seen[fp] {
			result.Duplicates = append(result.Duplicates, n.ID)
		}
		seen[fp] = true
	}
	return result
}
