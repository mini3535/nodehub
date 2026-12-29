package panel

import (
	"slices"
	"strings"

	"nodehub/internal/catalog"
)

func (d *Data) build(sub catalog.Subscription, redact bool) (catalog.Snapshot, error) {
	if sub.Scope == "chains" {
		return catalog.BuildChains(sub, d.Nodes, d.Chains, d.Policies, redact)
	}
	return catalog.Build(sub, d.Nodes, d.Policies, redact)
}
func (d *Data) warnings(sub catalog.Subscription) []string {
	if sub.Scope != "chains" {
		return catalog.FormatWarnings(sub, d.Nodes)
	}
	sub.Scope = "nodes"
	var udp bool
	for _, c := range d.Chains {
		if !slices.Contains(sub.Chains, c.ID) {
			continue
		}
		sub.Nodes = append(sub.Nodes, c.Nodes...)
		for _, id := range c.Nodes[1:] {
			if n := d.node(id); n != nil && (n.Type == "hysteria2" || n.Type == "tuic") {
				udp = true
			}
		}
	}
	out := catalog.FormatWarnings(sub, d.Nodes)
	out = append(out, "订阅中含每一跳的连接凭据，仅向可信设备分发。客户端按链路顺序连接，面板不转发流量。")
	if udp {
		out = append(out, "后续节点使用 UDP 传输。请确认此前各跳和客户端均支持 UDP。")
	}
	return out
}
func (d *Data) changeChain(op string, in Request) (string, error) {
	if op == "chains/delete" {
		for _, sub := range d.Subs {
			if slices.Contains(sub.Chains, in.ID) {
				return "", bad("请先调整引用此链路的订阅「" + sub.Name + "」")
			}
		}
		i := slices.IndexFunc(d.Chains, func(c catalog.Chain) bool { return c.ID == in.ID })
		if i < 0 {
			return "", bad("链路不存在")
		}
		d.event("删除链路", d.Chains[i].Name)
		d.Chains = slices.Delete(d.Chains, i, i+1)
		return in.ID, nil
	}
	c := in.Chain
	c.Name = strings.TrimSpace(c.Name)
	if err := catalog.ValidateChain(c, d.Nodes); err != nil {
		return "", bad(err.Error())
	}
	for _, other := range d.Chains {
		if other.ID != c.ID && other.Name == c.Name {
			return "", bad("链路名称已被使用")
		}
	}
	if c.ID == "" {
		if len(d.Chains) >= 100 {
			return "", bad("最多 100 条链路")
		}
		c.ID = catalog.ID()
		d.Chains = append(d.Chains, c)
	} else {
		i := slices.IndexFunc(d.Chains, func(v catalog.Chain) bool { return v.ID == c.ID })
		if i < 0 {
			return "", bad("链路不存在")
		}
		d.Chains[i] = c
	}
	d.event("保存链路", c.Name)
	return c.ID, nil
}
