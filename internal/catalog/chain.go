package catalog

import (
	"errors"
	"fmt"
	"maps"
	"strings"
)

// Chain stores stable IDs from the first hop to the exit. Copies are renamed
// only during rendering, so two routes may share nodes without sharing links.
type Chain struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Nodes    []string `json:"nodes"`
	Disabled bool     `json:"disabled"`
}

func (c Chain) validate() error {
	if !ValidLabel(c.Name, 50) || strings.HasPrefix(c.Name, "NH · ") || reservedName(c.Name) {
		return errors.New("请使用 1–50 字的链路名，避开内置策略名和 NH · 前缀")
	}
	if len(c.Nodes) < 2 || len(c.Nodes) > 6 {
		return errors.New("每条链路需要 2–6 个节点")
	}
	seen := map[string]bool{}
	for _, id := range c.Nodes {
		if id == "" || seen[id] {
			return errors.New("请选择不同的节点，链路中不能重复经过同一节点")
		}
		seen[id] = true
	}
	return nil
}

// ValidateChain permits saving an inactive draft while a hop is disabled.
func ValidateChain(c Chain, nodes []Node) error {
	if err := c.validate(); err != nil {
		return err
	}
	byID := make(map[string]Node, len(nodes))
	for _, n := range nodes {
		byID[n.ID] = n
	}
	for _, id := range c.Nodes {
		n, ok := byID[id]
		if !ok {
			return errors.New("链路节点已不存在，请重新选择")
		}
		if !c.Disabled && n.Disabled {
			return fmt.Errorf("请先启用节点「%s」或停用该链路", n.Name)
		}
		if err := n.Check(); err != nil {
			return fmt.Errorf("节点「%s」%w", n.Name, err)
		}
	}
	return nil
}

// BuildChains exposes only the exit of each route as a selectable option.
// Any invalid dependency stops the whole publish; never substitute a direct hop.
func BuildChains(sub Subscription, nodes []Node, chains []Chain, policies []Policy, redact bool) (Snapshot, error) {
	snap := Snapshot{Format: sub.Format}
	if sub.Scope != "chains" || (sub.Format != "full" && sub.Format != "singbox") {
		return snap, errors.New("链路仅支持 Mihomo 完整配置和 sing-box")
	}
	if len(sub.Chains) < 1 || len(sub.Chains) > 100 {
		return snap, errors.New("请选择 1–100 条链路")
	}
	byID := make(map[string]Node, len(nodes))
	for _, n := range nodes {
		byID[n.ID] = n
	}
	routes := map[string]Chain{}
	for _, c := range chains {
		routes[c.ID] = c
	}
	var selected []Node
	var proxies []map[string]any
	exits := []string{}
	via := map[string]string{}
	used := map[string]bool{}
	for _, id := range sub.Chains {
		c, ok := routes[id]
		if !ok || id == "" || used[c.Name] {
			return snap, errors.New("链路不存在或重复，请重新选择")
		}
		used[c.Name] = true
		if c.Disabled {
			return snap, fmt.Errorf("链路「%s」已停用，请调整订阅或重新启用", c.Name)
		}
		if err := c.validate(); err != nil {
			return snap, err
		}
		prior := ""
		var digest []any
		for i, hop := range c.Nodes {
			n, ok := byID[hop]
			if !ok {
				return snap, fmt.Errorf("链路「%s」第 %d 跳缺少节点", c.Name, i+1)
			}
			if n.Disabled {
				return snap, fmt.Errorf("链路「%s」的节点「%s」已停用", c.Name, n.Name)
			}
			n.Options = maps.Clone(n.Options)
			if err := n.Validate(); err != nil {
				return snap, fmt.Errorf("节点「%s」配置有误，%w", n.Name, err)
			}
			n.Name = c.Name
			if i < len(c.Nodes)-1 {
				n.Name = fmt.Sprintf("NH · %s · %d", c.Name, i+1)
			}
			proxy := n.Proxy(redact)
			if prior != "" {
				via[n.Name] = prior
				proxy["dialer-proxy"] = prior
			}
			prior = n.Name
			selected = append(selected, n)
			proxies = append(proxies, proxy)
			digest = append(digest, proxy)
		}
		exits = append(exits, c.Name)
		snap.Members = append(snap.Members, Member{ID: "chain:" + id, Name: c.Name, Digest: Hash(digest)})
	}
	if sub.Format == "singbox" {
		var err error
		snap.Data, err = buildSingBox(selected, exits, via, redact)
		return snap, err
	}
	return buildYAML(snap, sub, policies, proxies, exits)
}
