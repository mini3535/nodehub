package catalog

import (
	"errors"
	"fmt"
	"maps"
	"net/netip"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

type Policy struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Mode    string   `json:"mode"`
	Rules   []string `json:"rules"`
	Default string   `json:"default"`
}

type Subscription struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Format   string   `json:"format"`
	Scope    string   `json:"scope"`
	Groups   []string `json:"groups"`
	Nodes    []string `json:"nodes"`
	Chains   []string `json:"chains,omitempty"`
	Excluded []string `json:"excluded"`
	PolicyID string   `json:"policyId"`
	Current  int      `json:"current"`
	Last     int      `json:"last"`
	Single   bool     `json:"single,omitempty"`
	Ordered  bool     `json:"ordered,omitempty"`
}

func (sub Subscription) Contains(n Node) bool {
	if slices.Contains(sub.Excluded, n.ID) {
		return false
	}
	switch sub.Scope {
	case "all":
		return true
	case "nodes":
		return slices.Contains(sub.Nodes, n.ID)
	case "groups":
		for _, g := range n.Groups {
			if slices.Contains(sub.Groups, g) {
				return true
			}
		}
	}
	return false
}
func (p *Policy) Validate() error {
	p.Name = strings.TrimSpace(p.Name)
	if !ValidLabel(p.Name, 50) || !slices.Contains([]string{"select", "url-test", "fallback"}, p.Mode) || !slices.Contains([]string{"DIRECT", "REJECT", "节点选择"}, p.Default) {
		return errors.New("请检查策略名称、类型和兜底动作")
	}
	if len(p.Rules) > 300 {
		return errors.New("单个策略最多 300 条规则")
	}
	for i, rule := range p.Rules {
		parts := strings.Split(strings.TrimSpace(rule), ",")
		bad := fmt.Errorf("第 %d 条规则无效，格式例如 DOMAIN-SUFFIX,example.com,DIRECT", i+1)
		if len(parts) != 3 {
			return bad
		}
		for j := range parts {
			parts[j] = strings.TrimSpace(parts[j])
		}
		parts[0] = strings.ToUpper(parts[0])
		parts[2] = strings.ToUpper(parts[2])
		if !slices.Contains([]string{"DIRECT", "REJECT", "节点选择"}, parts[2]) {
			return bad
		}
		switch parts[0] {
		case "DOMAIN-SUFFIX", "DOMAIN":
			if !ValidHost(parts[1]) {
				return bad
			}
		case "DOMAIN-KEYWORD":
			if !ValidLabel(parts[1], 80) {
				return bad
			}
		case "IP-CIDR", "IP-CIDR6":
			prefix, err := netip.ParsePrefix(parts[1])
			if err != nil || prefix.Addr().Is6() != (parts[0] == "IP-CIDR6") {
				return bad
			}
		default:
			return bad
		}
		p.Rules[i] = strings.Join(parts, ",")
	}
	if p.Rules == nil {
		p.Rules = []string{}
	}
	return nil
}

type Member struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Digest string `json:"digest"`
}
type Snapshot struct {
	Format  string   `json:"format"`
	Data    string   `json:"data"`
	Members []Member `json:"members"`
}
type Diff struct {
	Added         []string `json:"added"`
	Changed       []string `json:"changed"`
	Removed       []string `json:"removed"`
	Dirty         bool     `json:"dirty"`
	FormatChanged bool     `json:"formatChanged"`
}

func (s Snapshot) Compare(prior Snapshot) Diff {
	result := Diff{Added: []string{}, Changed: []string{}, Removed: []string{}, Dirty: s.Data != prior.Data, FormatChanged: prior.Format != "" && prior.Format != s.Format}
	old := map[string]Member{}
	for _, m := range prior.Members {
		old[m.ID] = m
	}
	for _, m := range s.Members {
		if prev, ok := old[m.ID]; !ok {
			result.Added = append(result.Added, m.Name)
		} else if prev.Digest != m.Digest {
			result.Changed = append(result.Changed, m.Name)
		}
		delete(old, m.ID)
	}
	for _, m := range prior.Members {
		if _, ok := old[m.ID]; ok {
			result.Removed = append(result.Removed, m.Name)
		}
	}
	return result
}

// Build only uses typed, validated fields. No remote rules or local file paths
// are taken from imported files. A preview is a different, redacted rendering.
func Build(sub Subscription, nodes []Node, policies []Policy, redact bool) (Snapshot, error) {
	var snap Snapshot
	var selected []Node
	var proxies []map[string]any
	names := []string{}
	used := map[string]bool{}
	// A converted subscription keeps the pasted order, including when it
	// reuses records that were already in a differently sorted library.
	if sub.Ordered && sub.Scope == "nodes" {
		byID := make(map[string]Node, len(nodes))
		for _, n := range nodes {
			byID[n.ID] = n
		}
		nodes = make([]Node, 0, len(sub.Nodes))
		for _, id := range sub.Nodes {
			if n, ok := byID[id]; ok {
				nodes = append(nodes, n)
			}
		}
	}
	for _, n := range nodes {
		if n.Disabled || !sub.Contains(n) {
			continue
		}
		n.Options = maps.Clone(n.Options)
		if err := n.Validate(); err != nil {
			return snap, fmt.Errorf("节点「%s」配置有误，%w", n.Name, err)
		}
		if used[n.Name] {
			return snap, errors.New("节点重名，请先修改")
		}
		used[n.Name] = true
		names = append(names, n.Name)
		selected = append(selected, n)
		digest := ""
		switch sub.Format {
		case "full", "provider":
			proxy := n.Proxy(redact)
			proxies = append(proxies, proxy)
			digest = Hash(proxy)
		case "links", "base64":
			digest = Hash([]string{n.Name, n.Fingerprint()})
		case "singbox":
			digest = Hash(n.Proxy(redact))
		}
		snap.Members = append(snap.Members, Member{n.ID, n.Name, digest})
	}
	if len(selected) == 0 {
		return snap, errors.New("没有可用节点。请检查订阅范围与节点启用状态")
	}
	snap.Format = sub.Format
	var err error
	switch sub.Format {
	case "links", "base64":
		snap.Data, err = buildLinks(selected, sub.Format == "base64", redact)
		return snap, err
	case "singbox":
		snap.Data, err = buildSingBox(selected, names, nil, redact)
		return snap, err
	}
	return buildYAML(snap, sub, policies, proxies, names)
}

func buildYAML(snap Snapshot, sub Subscription, policies []Policy, proxies []map[string]any, names []string) (Snapshot, error) {
	out := map[string]any{"proxies": proxies}
	switch sub.Format {
	case "full":
		i := slices.IndexFunc(policies, func(p Policy) bool { return p.ID == sub.PolicyID })
		if i < 0 {
			return snap, errors.New("请为完整配置选择策略")
		}
		p := policies[i]
		group := map[string]any{"name": "节点选择", "type": p.Mode, "proxies": names}
		if p.Mode != "select" {
			group["url"] = "https://www.gstatic.com/generate_204"
			group["interval"] = 300
			group["lazy"] = true
			if p.Mode == "url-test" {
				group["tolerance"] = 60
			}
		}
		out["mode"] = "rule"
		out["proxy-groups"] = []any{group}
		out["rules"] = append(slices.Clone(p.Rules), "MATCH,"+p.Default)
	case "provider":
	default:
		return snap, errors.New("未知的订阅类型")
	}
	data, err := yaml.Marshal(out)
	if err != nil {
		return snap, err
	}
	snap.Data = string(data)
	return snap, nil
}
