package panel

import (
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"nodehub/internal/catalog"
)

// Request is the typed payload shared by small, explicit management actions.
// A stale browser cannot accidentally overwrite a more recent edit.
type Request struct {
	Rev          int64                `json:"rev"`
	ID           string               `json:"id"`
	IDs          []string             `json:"ids"`
	Node         catalog.Node         `json:"node"`
	Group        catalog.Group        `json:"group"`
	Server       catalog.Server       `json:"server"`
	Policy       catalog.Policy       `json:"policy"`
	Chain        catalog.Chain        `json:"chain"`
	Sub          catalog.Subscription `json:"sub"`
	Name         string               `json:"name"`
	Mode         string               `json:"mode"`
	Text         string               `json:"text"`
	Tags         []string             `json:"tags"`
	Groups       []string             `json:"groups"`
	Indices      []int                `json:"indices"`
	Version      int                  `json:"version"`
	Expires      int64                `json:"expires"`
	Rename       bool                 `json:"rename"`
	ResolveNames bool                 `json:"resolveNames"`
	SkipInvalid  bool                 `json:"skipInvalid"`
	Ticket       string               `json:"ticket"`
	Include      string               `json:"include"`
	Exclude      string               `json:"exclude"`
	Protocol     string               `json:"protocol"`
	User         UserSpec             `json:"user"`
	UserID       string               `json:"userId"`
	Password     string               `json:"password"`
	sources      []catalog.Source
}
type Preview struct {
	ID       string       `json:"id"`
	Name     string       `json:"name"`
	Count    int          `json:"count"`
	Devices  []string     `json:"devices"`
	YAML     string       `json:"yaml"`
	Format   string       `json:"format"`
	Warnings []string     `json:"warnings,omitempty"`
	Diff     catalog.Diff `json:"diff"`
}

func (s *Store) preview(in Request) ([]Preview, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	d := &s.data
	if d.Rev != in.Rev {
		return nil, ErrConflict
	}
	if len(in.IDs) == 0 || len(in.IDs) > 32 || !unique(in.IDs) {
		return nil, bad("请选 1–32 个不同订阅")
	}
	result := []Preview{}
	for _, id := range in.IDs {
		sub := d.sub(id)
		if sub == nil {
			return nil, bad("订阅不存在")
		}
		snap, err := d.build(*sub, false)
		if err != nil {
			return nil, bad(sub.Name + " · " + err.Error())
		}
		prior, err := s.snapshot(s.db, id, sub.Current)
		if err != nil {
			return nil, err
		}
		p := Preview{ID: id, Name: sub.Name, Format: sub.Format, Count: len(snap.Members), Diff: snap.Compare(prior), Devices: []string{}, Warnings: d.warnings(*sub)}
		if len(in.IDs) == 1 {
			safe, err := d.build(*sub, true)
			if err != nil {
				return nil, err
			}
			p.YAML = safe.Data
		}
		for _, dev := range d.Devices {
			if dev.SubID == id && d.allowed(dev) {
				p.Devices = append(p.Devices, dev.Name)
			}
		}
		result = append(result, p)
	}
	return result, nil
}
func unique(ss []string) bool {
	seen := map[string]bool{}
	for _, s := range ss {
		if s == "" || seen[s] {
			return false
		}
		seen[s] = true
	}
	return true
}
func addOnce(ss []string, v string) []string {
	if !slices.Contains(ss, v) {
		return append(ss, v)
	}
	return ss
}
func without(ss []string, v string) []string {
	return slices.DeleteFunc(ss, func(id string) bool { return id == v })
}
func (d *Data) groupsOK(ids []string) bool {
	if !unique(ids) || len(ids) > 100 {
		return false
	}
	for _, id := range ids {
		if !slices.ContainsFunc(d.Groups, func(g catalog.Group) bool { return g.ID == id }) {
			return false
		}
	}
	return true
}
func (d *Data) nodesOK(ids []string) bool {
	if len(ids) > len(d.Nodes) || !unique(ids) {
		return false
	}
	valid := map[string]bool{}
	for _, n := range d.Nodes {
		valid[n.ID] = true
	}
	for _, id := range ids {
		if !valid[id] {
			return false
		}
	}
	return true
}
func (d *Data) saveNode(n catalog.Node) (string, error) {
	if err := n.Validate(); err != nil {
		return "", bad(err.Error())
	}
	if !d.groupsOK(n.Groups) {
		return "", bad("节点组无效")
	}
	if n.ServerID != "" && !slices.ContainsFunc(d.Servers, func(s catalog.Server) bool { return s.ID == n.ServerID }) {
		return "", bad("服务器不存在")
	}
	fp := n.Fingerprint()
	for _, other := range d.Nodes {
		if other.ID == n.ID {
			continue
		}
		if other.Name == n.Name {
			return "", bad("名称已被使用")
		}
		if other.Fingerprint() == fp {
			return "", bad("配置与「" + other.Name + "」重复")
		}
	}
	if n.ID == "" {
		if len(d.Nodes) >= catalog.MaxNodes {
			return "", bad("已达 3000 个节点上限")
		}
		n.ID = catalog.ID()
		n.Source = "manual"
		d.Nodes = append([]catalog.Node{n}, d.Nodes...)
		d.event("创建节点", n.Name)
	} else {
		old := d.node(n.ID)
		if old == nil {
			return "", bad("节点不存在")
		}
		n.Source = old.Source
		*old = n
		d.event("编辑节点", n.Name)
	}
	return n.ID, nil
}
func (d *Data) importNodes(in Request) (int, error) {
	rows, e := catalog.ParseEntries(in.Text, d.Nodes, in.Rename)
	if e != nil {
		return 0, bad(e.Error())
	}
	if !d.groupsOK(in.Groups) {
		return 0, bad("请检查节点组")
	}
	var list []catalog.Node
	selected := map[int]bool{}
	for _, index := range in.Indices {
		if index < 1 || index > len(rows) || selected[index] || rows[index-1].Status != "ready" {
			return 0, bad("选中的条目有误，请重新预览")
		}
		selected[index] = true
	}
	for _, r := range rows {
		if r.Status != "ready" || !selected[r.Index] {
			continue
		}
		n := r.Node
		n.ID = catalog.ID()
		n.Groups = append([]string{}, in.Groups...)
		n.Tags, e = catalog.Tags(in.Tags)
		if e != nil {
			return 0, bad(e.Error())
		}
		list = append(list, n)
	}
	if len(list) == 0 {
		return 0, bad("请选中要导入的有效节点")
	}
	if len(d.Nodes)+len(list) > catalog.MaxNodes {
		return 0, bad("导入后将超过 3000 个节点")
	}
	d.Nodes = append(list, d.Nodes...)
	d.event("批量导入", fmt.Sprintf("新增 %d 个节点", len(list)))
	return len(list), nil
}
func (d *Data) batch(in Request) error {
	if len(in.IDs) == 0 || !d.nodesOK(in.IDs) {
		return bad("请先选择有效节点")
	}
	chosen := map[string]bool{}
	for _, id := range in.IDs {
		chosen[id] = true
	}
	labels := map[string]string{"enable": "启用节点", "disable": "停用节点", "delete": "删除节点", "tags": "添加标签", "group": "加入节点组", "ungroup": "移出节点组", "exclude": "移出订阅", "include": "恢复订阅范围", "order": "调整顺序"}
	title := labels[in.Mode]
	if title == "" {
		return bad("不支持的批量操作")
	}
	switch in.Mode {
	case "delete":
		for _, c := range d.Chains {
			for _, id := range c.Nodes {
				if chosen[id] {
					return bad("请先从链路「" + c.Name + "」移除要删除的节点")
				}
			}
		}
		d.Nodes = slices.DeleteFunc(d.Nodes, func(n catalog.Node) bool { return chosen[n.ID] })
		for i := range d.Subs {
			a := &d.Subs[i]
			a.Nodes = slices.DeleteFunc(a.Nodes, func(id string) bool { return chosen[id] })
			a.Excluded = slices.DeleteFunc(a.Excluded, func(id string) bool { return chosen[id] })
		}
	case "exclude", "include":
		sub := d.sub(in.ID)
		if sub == nil || sub.Scope == "chains" {
			return bad("请选择普通节点订阅，链路成员请在链式代理中修改")
		}
		for _, id := range in.IDs {
			if in.Mode == "exclude" {
				sub.Excluded = addOnce(sub.Excluded, id)
			} else {
				sub.Excluded = without(sub.Excluded, id)
			}
		}
	case "order":
		if len(d.Nodes) != len(in.IDs) {
			return bad("排序需包含全部节点")
		}
		byID := map[string]catalog.Node{}
		for _, n := range d.Nodes {
			byID[n.ID] = n
		}
		for i, id := range in.IDs {
			d.Nodes[i] = byID[id]
		}
	default:
		if in.Mode == "tags" && len(in.Tags) == 0 {
			return bad("请填写标签")
		}
		if (in.Mode == "group" || in.Mode == "ungroup") && !d.groupsOK([]string{in.ID}) {
			return bad("请先选择节点组")
		}
		for i := range d.Nodes {
			n := &d.Nodes[i]
			if !chosen[n.ID] {
				continue
			}
			switch in.Mode {
			case "enable":
				n.Disabled = false
			case "disable":
				n.Disabled = true
			case "tags":
				tags, e := catalog.Tags(append(n.Tags, in.Tags...))
				if e != nil {
					return bad(e.Error())
				}
				n.Tags = tags
			case "group":
				n.Groups = addOnce(n.Groups, in.ID)
			case "ungroup":
				n.Groups = without(n.Groups, in.ID)
			}
		}
	}
	d.event(title, fmt.Sprintf("共 %d 个节点", len(in.IDs)))
	return nil
}
func (d *Data) saveSub(a catalog.Subscription) (string, error) {
	a.Name = strings.TrimSpace(a.Name)
	if !catalog.ValidLabel(a.Name, 60) {
		return "", bad("请填写 1–60 字的订阅名称")
	}
	for _, v := range d.Subs {
		if a.Name == v.Name && a.ID != v.ID {
			return "", bad("订阅名称已被使用")
		}
	}
	if !d.groupsOK(a.Groups) || !d.nodesOK(a.Nodes) || !d.nodesOK(a.Excluded) {
		return "", bad("节点或分组已变更，请刷新")
	}
	if a.Scope != "chains" {
		a.Chains = nil
	}
	switch a.Scope {
	case "chains":
		a.Groups, a.Nodes, a.Excluded = []string{}, []string{}, []string{}
		a.Ordered = false
		if _, err := d.build(a, true); err != nil {
			return "", bad(err.Error())
		}
	case "all":
		a.Groups = []string{}
		a.Nodes = []string{}
	case "groups":
		a.Nodes = []string{}
		if len(a.Groups) == 0 {
			return "", bad("请选择至少一个节点组")
		}
	case "nodes":
		a.Groups = []string{}
		if len(a.Nodes) == 0 {
			return "", bad("请至少选择一个节点")
		}
	default:
		return "", bad("请选择节点范围")
	}
	if a.Excluded == nil {
		a.Excluded = []string{}
	}
	if ext, _ := catalog.FileType(a.Format); ext == "" {
		return "", bad("未知的订阅格式")
	}
	if a.Format != "full" {
		a.PolicyID = ""
	} else if !slices.ContainsFunc(d.Policies, func(p catalog.Policy) bool { return p.ID == a.PolicyID }) {
		return "", bad("完整订阅需要可用的分流策略")
	}
	if a.ID == "" {
		if len(d.Subs) >= 100 {
			return "", bad("最多支持 100 份订阅")
		}
		a.ID = catalog.ID()
		a.Current = 0
		a.Last = 0
		a.Single = false
		d.Subs = append(d.Subs, a)
		d.event("创建订阅", a.Name)
	} else {
		prev := d.sub(a.ID)
		if prev == nil {
			return "", bad("订阅不存在")
		}
		a.Current = prev.Current
		a.Last = prev.Last
		a.Single = prev.Single && a.Scope == "nodes" && len(a.Nodes) == 1 && slices.Equal(a.Nodes, prev.Nodes) && a.Format == "full" && a.PolicyID == "select"
		*prev = a
		d.event("编辑订阅", a.Name)
	}
	return a.ID, nil
}
func (d *Data) issue(subID, name string, expires int64, userID string) (string, error) {
	name = strings.TrimSpace(name)
	if !catalog.ValidLabel(name, 50) {
		return "", bad("请填写设备名称")
	}
	a := d.sub(subID)
	if a == nil || a.Current == 0 {
		return "", bad("请先发布订阅")
	}
	expires, err := d.deviceExpiry(userID, subID, "", expires)
	if err != nil {
		return "", err
	}
	if userID != "" {
		// Bound retained history for each self-service account.
		inactive := 0
		d.Devices = slices.DeleteFunc(d.Devices, func(v Device) bool {
			if v.UserID != userID || v.valid() {
				return false
			}
			inactive++
			return inactive > 5
		})
	}
	if len(d.Devices) >= 1000 {
		return "", bad("授权记录已到上限，请清理失效记录")
	}
	token := newToken()
	device := Device{ID: catalog.ID(), Name: name, SubID: a.ID, UserID: userID, Digest: digest(token), Created: time.Now().Unix(), Expires: expires}
	d.Devices = append([]Device{device}, d.Devices...)
	d.event("签发链接", a.Name+" · "+name)
	return token, nil
}

// action commits all requested changes or none. Responses never include
// credentials except when a new one-time device link is first issued.
func (s *Store) action(op string, in Request) (map[string]any, error) {
	result := map[string]any{"ok": true}
	if in.Rev <= 0 {
		return nil, ErrConflict
	}
	err := s.write(in.Rev, func(d *Data, tx *sql.Tx) error {
		switch op {
		case "nodes/save":
			id, e := d.saveNode(in.Node)
			result["id"] = id
			return e
		case "nodes/assign":
			n := d.node(in.ID)
			if n == nil || !d.groupsOK(in.Groups) {
				return bad("节点或分组已变更，请刷新")
			}
			n.Groups = append([]string{}, in.Groups...)
			d.event("调整节点分组", n.Name)
		case "nodes/batch":
			return d.batch(in)
		case "import/apply":
			n, e := d.importNodes(in)
			result["count"] = n
			return e
		case "convert/issue":
			return s.issueConversion(d, tx, in, result)
		case "probes/issue", "probes/rotate", "probes/revoke":
			return d.probeAction(tx, op, in.ID, result)
		case "groups/save", "groups/delete", "servers/save", "servers/delete", "policies/save", "policies/delete":
			if op == "servers/delete" {
				if err := d.dropProbe(tx, in.ID); err != nil {
					return err
				}
			}
			if op == "servers/save" {
				for _, v := range d.Servers {
					if v.ID == in.Server.ID && v.Host != strings.TrimSpace(in.Server.Host) && slices.ContainsFunc(d.Probes, func(p Probe) bool { return p.ServerID == v.ID }) {
						return bad("请先停用原主机探针，再更改服务器地址")
					}
				}
			}
			id, e := d.metadata(op, in)
			result["id"] = id
			return e
		case "chains/save", "chains/delete":
			id, e := d.changeChain(op, in)
			result["id"] = id
			return e
		case "subs/save":
			id, e := d.saveSub(in.Sub)
			result["id"] = id
			return e
		case "subs/publish":
			if len(in.IDs) == 0 || len(in.IDs) > 32 || !unique(in.IDs) {
				return bad("请选 1–32 个不同订阅")
			}
			for _, id := range in.IDs {
				a := d.sub(id)
				if a == nil {
					return bad("订阅不存在")
				}
				if err := s.publish(d, tx, a); err != nil {
					return err
				}
			}
		case "subs/rollback":
			a := d.sub(in.ID)
			if a == nil || in.Version <= 0 || a.Current == in.Version {
				return bad("请选择已发布的其他版本")
			}
			if _, e := s.snapshot(tx, a.ID, in.Version); e != nil {
				return bad("版本不可用")
			}
			a.Current = in.Version
			d.event("切换发布版本", fmt.Sprintf("%s · v%d", a.Name, a.Current))
		case "subs/delete":
			a := d.sub(in.ID)
			if a == nil {
				return bad("订阅不存在")
			}
			d.event("删除订阅", a.Name)
			for i := range d.Users {
				d.Users[i].Subs = without(d.Users[i].Subs, in.ID)
			}
			d.Subs = slices.DeleteFunc(d.Subs, func(v catalog.Subscription) bool { return v.ID == in.ID })
			d.Devices = slices.DeleteFunc(d.Devices, func(v Device) bool { return v.SubID == in.ID })
			d.Releases = slices.DeleteFunc(d.Releases, func(v Release) bool { return v.SubID == in.ID })
			_, e := tx.Exec("DELETE FROM releases WHERE sub=?", in.ID)
			return e
		case "nodes/share":
			n := d.node(in.ID)
			if n == nil || n.Disabled {
				return bad("只能分享已启用的节点")
			}
			var subID string
			for _, a := range d.Subs {
				if a.Single && len(a.Nodes) == 1 && a.Nodes[0] == n.ID {
					subID = a.ID
					break
				}
			}
			if subID == "" {
				label := []rune(n.Name)
				if len(label) > 38 {
					label = label[:38]
				}
				var e error
				subID, e = d.saveSub(catalog.Subscription{Name: "单节点 · " + string(label) + " · " + catalog.ID()[:5], Format: "full", Scope: "nodes", Nodes: []string{n.ID}, PolicyID: "select"})
				if e != nil {
					return e
				}
				sub := d.sub(subID)
				sub.Single = true
				if e := s.publish(d, tx, sub); e != nil {
					return e
				}
			} else {
				// Reuse the pinned release. Sharing again must not publish a draft
				// to devices that already use this subscription.
				sub := d.sub(subID)
				current, e := s.snapshot(tx, subID, sub.Current)
				if e != nil {
					return e
				}
				next, e := d.build(*sub, false)
				if e != nil || current.Data != next.Data {
					return bad("「" + sub.Name + "」有未发布的变更，请先在订阅管理中预览并发布，再分享此节点。")
				}
			}
			token, e := d.issue(subID, in.Name, in.Expires, "")
			result["token"] = token
			result["id"] = subID
			return e
		case "users/save":
			id, e := d.saveUser(in.User, in.Password)
			result["id"] = id
			return e
		case "users/delete":
			return d.removeUser(in.ID)
		case "devices/issue":
			token, e := d.issue(in.ID, in.Name, in.Expires, in.UserID)
			result["token"] = token
			return e
		case "devices/revoke", "devices/renew", "devices/delete":
			dev := d.device(in.ID)
			if dev == nil {
				return bad("设备授权不存在")
			}
			switch op {
			case "devices/revoke":
				dev.Digest = ""
				dev.Revoked = true
				d.event("撤销链接", dev.Name)
			case "devices/renew":
				return d.renew(dev, in.Expires, result)
			case "devices/delete":
				if dev.valid() {
					return bad("请先撤销链接")
				}
				d.event("清理授权", dev.Name)
				d.Devices = slices.DeleteFunc(d.Devices, func(v Device) bool { return v.ID == in.ID })
			}
		case "settings/url":
			raw := strings.TrimRight(strings.TrimSpace(in.Text), "/")
			if !ValidPublicURL(raw) {
				return bad("请使用 HTTPS 根地址，例如 https://sub.example.org")
			}
			d.PublicURL = raw
			d.event("系统设置", "已更新订阅域名")
		default:
			return bad("未知操作")
		}
		return nil
	})
	return result, err
}

func (d *Data) metadata(op string, in Request) (string, error) {
	switch op {
	case "groups/save":
		g := in.Group
		g.Name = strings.TrimSpace(g.Name)
		if !catalog.ValidLabel(g.Name, 40) {
			return "", bad("请输入 1–40 字的组名")
		}
		for _, v := range d.Groups {
			if g.Name == v.Name && g.ID != v.ID {
				return "", bad("组名已存在")
			}
		}
		if g.ID == "" {
			if len(d.Groups) >= 100 {
				return "", bad("最多 100 个分组")
			}
			g.ID = catalog.ID()
			d.Groups = append(d.Groups, g)
		} else {
			i := slices.IndexFunc(d.Groups, func(v catalog.Group) bool { return v.ID == g.ID })
			if i < 0 {
				return "", bad("节点组不存在")
			}
			d.Groups[i] = g
		}
		if in.IDs != nil {
			if !d.nodesOK(in.IDs) {
				return "", bad("部分节点已不存在")
			}
			members := map[string]bool{}
			for _, id := range in.IDs {
				members[id] = true
			}
			for i := range d.Nodes {
				n := &d.Nodes[i]
				if members[n.ID] {
					n.Groups = addOnce(n.Groups, g.ID)
				} else {
					n.Groups = without(n.Groups, g.ID)
				}
			}
		}
		d.event("保存节点组", g.Name)
		return g.ID, nil
	case "groups/delete":
		for _, a := range d.Subs {
			if slices.Contains(a.Groups, in.ID) {
				return "", bad("请先调整引用此组的订阅「" + a.Name + "」")
			}
		}
		if !d.groupsOK([]string{in.ID}) {
			return "", bad("节点组不存在")
		}
		for i := range d.Nodes {
			d.Nodes[i].Groups = without(d.Nodes[i].Groups, in.ID)
		}
		d.Groups = slices.DeleteFunc(d.Groups, func(v catalog.Group) bool {
			if v.ID == in.ID {
				d.event("删除节点组", v.Name)
				return true
			}
			return false
		})
	case "servers/save":
		v := in.Server
		v.Name = strings.TrimSpace(v.Name)
		v.Host = strings.TrimSpace(v.Host)
		if !catalog.ValidLabel(v.Name, 60) || !catalog.ValidHost(v.Host) || len(v.Note) > 1000 {
			return "", bad("请检查服务器名称、主机地址或备注")
		}
		if v.ID == "" {
			if len(d.Servers) >= 500 {
				return "", bad("服务器数量已达上限")
			}
			v.ID = catalog.ID()
			d.Servers = append(d.Servers, v)
		} else {
			i := slices.IndexFunc(d.Servers, func(s catalog.Server) bool { return s.ID == v.ID })
			if i < 0 {
				return "", bad("服务器不存在")
			}
			d.Servers[i] = v
		}
		d.event("保存服务器", v.Name)
		return v.ID, nil
	case "servers/delete":
		if !slices.ContainsFunc(d.Servers, func(v catalog.Server) bool { return v.ID == in.ID }) {
			return "", bad("服务器不存在")
		}
		for i := range d.Nodes {
			if d.Nodes[i].ServerID == in.ID {
				d.Nodes[i].ServerID = ""
			}
		}
		d.Servers = slices.DeleteFunc(d.Servers, func(v catalog.Server) bool {
			if v.ID == in.ID {
				d.event("移除服务器", v.Name)
				return true
			}
			return false
		})
	case "policies/save":
		p := in.Policy
		if err := p.Validate(); err != nil {
			return "", bad(err.Error())
		}
		for _, a := range d.Policies {
			if a.Name == p.Name && a.ID != p.ID {
				return "", bad("策略名称已使用")
			}
		}
		if p.ID == "" {
			if len(d.Policies) >= 100 {
				return "", bad("策略数量已达上限")
			}
			p.ID = catalog.ID()
			d.Policies = append(d.Policies, p)
		} else {
			i := slices.IndexFunc(d.Policies, func(v catalog.Policy) bool { return v.ID == p.ID })
			if i < 0 {
				return "", bad("策略不存在")
			}
			d.Policies[i] = p
		}
		d.event("保存分流策略", p.Name)
		return p.ID, nil
	case "policies/delete":
		if !slices.ContainsFunc(d.Policies, func(v catalog.Policy) bool { return v.ID == in.ID }) {
			return "", bad("策略不存在")
		}
		if slices.Contains([]string{"select", "speed", "backup"}, in.ID) {
			return "", bad("请保留基础模板")
		}
		for _, a := range d.Subs {
			if a.PolicyID == in.ID {
				return "", bad("请先修改引用此策略的订阅「" + a.Name + "」")
			}
		}
		d.Policies = slices.DeleteFunc(d.Policies, func(v catalog.Policy) bool {
			if v.ID == in.ID {
				d.event("删除分流策略", v.Name)
				return true
			}
			return false
		})
	default:
		return "", errors.New("unexpected metadata request")
	}
	return in.ID, nil
}
