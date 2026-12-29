package panel

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"nodehub/internal/catalog"
	"nodehub/internal/probe"
)

const probeHistory = 120
const probeOffline = 90

type Probe struct {
	ServerID string `json:"serverId"`
	Digest   string `json:"digest,omitempty"`
	Created  int64  `json:"created"`
}
type point struct {
	ServerID string `json:"serverId"`
	At       int64  `json:"at"`
	probe.Sample
}

func (d *Data) dropProbe(tx *sql.Tx, id string) error {
	d.Probes = slices.DeleteFunc(d.Probes, func(p Probe) bool { return p.ServerID == id })
	_, err := tx.Exec("DELETE FROM probe_samples WHERE server=?", id)
	return err
}
func (d *Data) probeAction(tx *sql.Tx, op, id string, result map[string]any) error {
	i := slices.IndexFunc(d.Servers, func(v catalog.Server) bool { return v.ID == id })
	if i < 0 {
		return bad("请先登记服务器")
	}
	active := slices.ContainsFunc(d.Probes, func(p Probe) bool { return p.ServerID == id })
	if active && op == "probes/issue" {
		return bad("该服务器已有探针，请使用重置功能")
	}
	if !active && op != "probes/issue" {
		return bad("请先接入探针")
	}
	if err := d.dropProbe(tx, id); err != nil {
		return err
	}
	if op != "probes/revoke" {
		key := newToken()
		result["probeToken"] = key
		d.Probes = append(d.Probes, Probe{ServerID: id, Digest: digest(key), Created: time.Now().Unix()})
	}
	d.event(map[string]string{"probes/issue": "接入探针", "probes/rotate": "重置探针", "probes/revoke": "停用探针"}[op], d.Servers[i].Name)
	return nil
}

var errProbeKey = errors.New("上报授权无效")
var errProbeRate = errors.New("上报过于频繁")

func (d *Data) probeOwner(hash string) string {
	for _, p := range d.Probes {
		if p.Digest == hash && hash != "" {
			return p.ServerID
		}
	}
	return ""
}

// Sample writes have their own bounded, encrypted table. They never change the
// catalog revision. Hold its read lock through commit for atomic revocation.
func (s *Store) record(hash string, m probe.Sample, at int64) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	id := s.data.probeOwner(hash)
	if id == "" {
		return errProbeKey
	}
	if !m.Valid() {
		return bad("请检查指标范围")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var latest int64
	err = tx.QueryRow("SELECT COALESCE(MAX(at),0) FROM probe_samples WHERE server=?", id).Scan(&latest)
	if err != nil {
		return err
	}
	if latest != 0 && at-latest < 10 {
		return errProbeRate
	}
	sealed, err := s.encode(fmt.Sprintf("probe:%s:%d", id, at), m)
	if err != nil {
		return err
	}
	if _, err = tx.Exec("INSERT INTO probe_samples(server,at,sealed) VALUES(?,?,?)", id, at, sealed); err != nil {
		return err
	}
	if _, err = tx.Exec(`DELETE FROM probe_samples WHERE server=? AND at <=
 (SELECT at FROM probe_samples WHERE server=? ORDER BY at DESC LIMIT 1 OFFSET ?)`, id, id, probeHistory); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Site) report(w http.ResponseWriter, r *http.Request) {
	key, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	d := s.store.read()
	if !ok || len(key) != 43 || d.probeOwner(digest(key)) == "" {
		reject(w, 401, errProbeKey.Error())
		return
	}
	var input struct {
		CPU         *float64 `json:"cpu"`
		MemoryUsed  *uint64  `json:"memoryUsed"`
		MemoryTotal uint64   `json:"memoryTotal"`
		DiskUsed    *uint64  `json:"diskUsed"`
		DiskTotal   uint64   `json:"diskTotal"`
		Uptime      *int64   `json:"uptime"`
	}
	if !body(w, r, &input, 2048) {
		return
	}
	if input.CPU == nil || input.MemoryUsed == nil || input.DiskUsed == nil || input.Uptime == nil {
		reject(w, 400, "上报数据不完整")
		return
	}
	m := probe.Sample{CPU: *input.CPU, MemoryUsed: *input.MemoryUsed, MemoryTotal: input.MemoryTotal, DiskUsed: *input.DiskUsed, DiskTotal: input.DiskTotal, Uptime: *input.Uptime}
	err := s.store.record(digest(key), m, time.Now().Unix())
	switch err {
	case nil:
		respond(w, 200, okResponse)
	case errProbeKey:
		reject(w, 401, err.Error())
	case errProbeRate:
		w.Header().Set("Retry-After", "10")
		reject(w, 429, err.Error())
	default:
		handleErr(w, err)
	}
}
func (s *Store) samples(server string) ([]point, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var rows *sql.Rows
	var err error
	if server == "" {
		rows, err = s.db.Query(`SELECT p.server,p.at,p.sealed FROM probe_samples p JOIN
      (SELECT server,MAX(at) AS at FROM probe_samples GROUP BY server) latest USING(server,at) ORDER BY p.server`)
	} else {
		rows, err = s.db.Query("SELECT server,at,sealed FROM probe_samples WHERE server=? ORDER BY at", server)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	points := []point{}
	for rows.Next() {
		var p point
		var b []byte
		if err = rows.Scan(&p.ServerID, &p.At, &b); err != nil {
			return nil, err
		}
		if err = s.decode(fmt.Sprintf("probe:%s:%d", p.ServerID, p.At), b, &p.Sample); err != nil {
			return nil, err
		}
		points = append(points, p)
	}
	return points, rows.Err()
}
