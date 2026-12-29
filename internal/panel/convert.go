package panel

import (
	"database/sql"
	"fmt"
	"strings"

	"nodehub/internal/catalog"
)

func (d *Data) convert(in Request, preview bool) (catalog.Conversion, []catalog.Node, error) {
	report, nodes, err := catalog.Convert(catalog.ConversionInput{
		Sub: in.Sub, Text: in.Text, IDs: in.IDs, Sources: in.sources,
		Rename: in.Rename, ResolveNames: in.ResolveNames, SkipInvalid: in.SkipInvalid,
		Include: in.Include, Exclude: in.Exclude, Protocol: in.Protocol,
	}, d.Nodes, d.Policies, preview)
	if err != nil {
		return report, nil, bad(err.Error())
	}
	return report, nodes, nil
}

// Persist the new nodes, named subscription, release, and authorization as
// one atomic action. A failed publish or invalid expiry leaves no changes.
func (s *Store) issueConversion(d *Data, tx *sql.Tx, in Request, result map[string]any) error {
	report, nodes, err := d.convert(in, false)
	if err != nil {
		return err
	}
	if report.Blocked != "" {
		return bad(report.Blocked)
	}
	if strings.TrimSpace(in.Sub.Name) == "" {
		return bad("请填写订阅名称")
	}
	sub := catalog.Subscription{Name: in.Sub.Name, Format: in.Sub.Format, Scope: "nodes", PolicyID: in.Sub.PolicyID, Ordered: true}
	if sub.PolicyID == "" {
		sub.PolicyID = "select"
	}
	var fresh []catalog.Node
	for _, n := range nodes {
		if n.ID == "" {
			n.ID = catalog.ID()
			fresh = append(fresh, n)
		}
		sub.Nodes = append(sub.Nodes, n.ID)
	}
	if len(fresh) > 0 {
		d.Nodes = append(fresh, d.Nodes...)
		d.event("转换并保存", fmt.Sprintf("新增 %d 个节点", len(fresh)))
	}
	id, err := d.saveSub(sub)
	if err != nil {
		return err
	}
	if err = s.publish(d, tx, d.sub(id)); err != nil {
		return err
	}
	token, err := d.issue(id, in.Name, in.Expires, "")
	if err != nil {
		return err
	}
	result["id"] = id
	result["token"] = token
	result["count"] = len(fresh)
	return nil
}
