package catalog

import (
	"errors"
	"fmt"
	"strings"
)

// DefaultPolicies supplies fresh templates to the server and browser builds.
func DefaultPolicies() []Policy {
	return []Policy{
		{ID: "select", Name: "手动选择", Mode: "select", Default: "节点选择", Rules: []string{}},
		{ID: "speed", Name: "自动选择", Mode: "url-test", Default: "节点选择", Rules: []string{}},
		{ID: "backup", Name: "故障转移", Mode: "fallback", Default: "节点选择", Rules: []string{}},
	}
}

// ConversionInput contains local data only. A server may supply previously
// fetched sources, but no conversion will attempt to fetch a URL.
type ConversionInput struct {
	Sub          Subscription `json:"sub"`
	Text         string       `json:"text"`
	Rename       bool         `json:"rename"`
	SkipInvalid  bool         `json:"skipInvalid"`
	Include      string       `json:"include"`
	Exclude      string       `json:"exclude"`
	Protocol     string       `json:"protocol"`
	IDs          []string     `json:"-"`
	ResolveNames bool         `json:"-"`
	Sources      []Source     `json:"-"`
}

type Conversion struct {
	Rows       []ImportRow `json:"rows"`
	Count      int         `json:"count"`
	New        int         `json:"new"`
	Invalid    int         `json:"invalid"`
	Duplicates int         `json:"duplicates"`
	Filtered   int         `json:"filtered"`
	CanResolve bool        `json:"canResolve,omitempty"`
	Blocked    string      `json:"blocked,omitempty"`
	Warnings   []string    `json:"warnings"`
	Data       string      `json:"data"`
	Filename   string      `json:"filename"`
	MIME       string      `json:"mime"`
}

func FormatWarnings(sub Subscription, nodes []Node) []string {
	spx, insecure := 0, 0
	for _, n := range nodes {
		if n.Disabled || !sub.Contains(n) {
			continue
		}
		if n.SpiderX != "" {
			spx++
		}
		if n.Options["skip-cert-verify"] == true {
			insecure++
		}
	}
	warnings := []string{}
	if spx > 0 && sub.Format != "links" && sub.Format != "base64" {
		warnings = append(warnings, fmt.Sprintf("%d 个 REALITY 节点含 spx。此格式不写入 spx，分享链接与 Base64 会保留。", spx))
	}
	if insecure > 0 {
		warnings = append(warnings, fmt.Sprintf("%d 个节点会跳过证书验证，请确认来源。", insecure))
	}
	return warnings
}

// Convert is read-only. Decisions about which records to reuse are repeated
// under the transaction lock when creating a new device subscription.
func Convert(in ConversionInput, nodes []Node, policies []Policy, preview bool) (Conversion, []Node, error) {
	c := Conversion{Rows: []ImportRow{}, Warnings: []string{}}
	format := in.Sub.Format
	ext, mime := FileType(format)
	if ext == "" {
		return c, nil, errors.New("请选择输出格式")
	}
	c.Filename = "nodehub-" + format + "." + ext
	c.MIME = mime
	sub := Subscription{Scope: "all", Format: format, PolicyID: in.Sub.PolicyID}
	if sub.PolicyID == "" {
		sub.PolicyID = "select"
	}
	var selected []Node
	include, exclude := strings.ToLower(strings.TrimSpace(in.Include)), strings.ToLower(strings.TrimSpace(in.Exclude))
	if len(include) > 256 || len(exclude) > 256 || len(in.Protocol) > 32 {
		return c, nil, errors.New("筛选条件过长")
	}
	keep := func(n Node) bool {
		name := strings.ToLower(n.Name)
		if in.Protocol != "" && n.Type != in.Protocol || !strings.Contains(name, include) || exclude != "" && strings.Contains(name, exclude) {
			c.Filtered++
			return false
		}
		return true
	}
	if len(in.IDs) > 0 {
		if in.Text != "" || len(in.Sources) != 0 || len(in.IDs) > len(nodes) {
			return c, nil, errors.New("请仅选择节点库中的有效节点")
		}
		wanted := map[string]bool{}
		for _, id := range in.IDs {
			if id == "" || wanted[id] {
				return c, nil, errors.New("请仅选择节点库中的有效节点")
			}
			wanted[id] = true
		}
		for _, n := range nodes {
			if !wanted[n.ID] {
				continue
			}
			delete(wanted, n.ID)
			if !keep(n) {
				continue
			}
			if n.Disabled {
				return c, nil, errors.New("请先移除或启用已停用的节点「" + n.Name + "」")
			}
			selected = append(selected, n)
		}
		if len(wanted) != 0 {
			return c, nil, errors.New("请仅选择节点库中的有效节点")
		}
	} else {
		sources := in.Sources
		if len(sources) == 0 {
			sources = []Source{{Line: 1, Data: []byte(in.Text)}}
		}
		rows, e := ParseSources(sources, nil, in.Rename)
		if e != nil {
			return c, nil, e
		}
		c.Rows = rows
		fingerprints := map[string]Node{}
		names := map[string]bool{}
		next := map[string]int{}
		resolved := 0
		for _, n := range nodes {
			fingerprints[n.Fingerprint()] = n
			names[n.Name] = true
		}
		for i, r := range rows {
			switch r.Status {
			case "duplicate":
				c.Duplicates++
				continue
			case "error":
				c.Invalid++
				continue
			}
			n := r.Node
			if !keep(n) {
				c.Rows[i].Status = "filtered"
				c.Rows[i].Message = "已筛除"
				continue
			}
			c.Rows[i].Message = strings.Replace(r.Message, "可导入", "可转换", 1)
			// A file can always be converted independently of the library.
			// Never enable a disabled node or replace credentials implicitly.
			if existing, ok := fingerprints[n.Fingerprint()]; ok {
				n.ID = existing.ID
				if existing.Disabled {
					c.Blocked = "节点库中的「" + existing.Name + "」已停用，请先启用再发布。"
					c.CanResolve = false
				} else if existing.Name != n.Name {
					if in.ResolveNames {
						n.Name = existing.Name
						c.Rows[i].Message = "复用节点库名称，原名「" + r.Name + "」"
						resolved++
					} else if c.Blocked == "" {
						c.Blocked = "节点库中已有相同配置「" + existing.Name + "」，名称与输入不同。"
						c.CanResolve = true
					}
				}
			} else {
				if names[n.Name] {
					if in.ResolveNames {
						n.Name = AvailableName(n.Name, names, next)
						c.Rows[i].Message = "已重命名，原名「" + r.Name + "」"
						resolved++
					} else if c.Blocked == "" {
						c.Blocked = "节点库中已有同名节点「" + n.Name + "」。"
						c.CanResolve = true
					}
				}
				names[n.Name] = true
				c.New++
			}
			c.Rows[i].Name = n.Name
			selected = append(selected, n)
		}
		if resolved > 0 {
			c.Warnings = append(c.Warnings, fmt.Sprintf("已调整 %d 个节点名称。相同配置复用库内名称，新配置重名时添加序号。请在解析明细中核对。", resolved))
		}
		if c.New+len(nodes) > MaxNodes {
			c.CanResolve = false
			c.Blocked = "加入后将超过 3000 个节点，无法保存为订阅。"
		}
	}
	c.Count = len(selected)
	if c.Count == 0 {
		if preview {
			return c, nil, nil
		}
		return c, nil, errors.New("没有可转换的有效节点")
	}
	if c.Invalid != 0 && !preview && !in.SkipInvalid {
		return c, nil, errors.New("仍有错误条目。请修正，或明确选择只转换有效节点")
	}
	c.Warnings = append(c.Warnings, FormatWarnings(sub, selected)...)
	snap, err := Build(sub, selected, policies, preview)
	if err != nil {
		return c, nil, err
	}
	c.Data = snap.Data
	return c, selected, nil
}
