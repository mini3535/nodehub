package catalog

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestLocalConversionBoundary(t *testing.T) {
	var in ConversionInput
	err := json.Unmarshal([]byte(`{"text":"trojan://unit-test-only@local.example.invalid:443#Example","sub":{"format":"full"},"ids":["x"],"sources":[{}],"resolveNames":true}`), &in)
	if err != nil || len(in.Sources) > 0 || len(in.IDs) > 0 || in.ResolveNames {
		t.Fatal("local input must not reference server state")
	}
	for _, format := range []string{"full", "provider", "singbox", "base64", "links"} {
		in.Sub.Format = format
		preview, _, err := Convert(in, nil, DefaultPolicies(), true)
		if err != nil || preview.Count != 1 || strings.Contains(preview.Data, "unit-test-only") {
			t.Fatal(format, "invalid preview", err)
		}
		output, _, err := Convert(in, nil, DefaultPolicies(), false)
		if err != nil || output.Count != 1 || output.Data == preview.Data {
			t.Fatal(format, "invalid export", err)
		}
	}
	in.Text = "https://sub.example.invalid/fictional"
	if _, _, err := Convert(in, nil, DefaultPolicies(), false); err == nil {
		t.Fatal("URL is not a local node")
	}
}
func TestLibraryConversionSelection(t *testing.T) {
	nodes := []Node{{ID: "one", Name: "A", Type: "socks5", Server: "one.example.invalid", Port: 1080}, {ID: "two", Name: "B", Type: "socks5", Server: "two.example.invalid", Port: 1080}}
	for _, ids := range [][]string{{"one", "one"}, {"three"}, {""}} {
		if _, _, err := Convert(ConversionInput{IDs: ids, Sub: Subscription{Format: "full"}}, nodes, DefaultPolicies(), true); err == nil {
			t.Fatal("invalid selection", ids)
		}
	}
	report, selected, err := Convert(ConversionInput{IDs: []string{"two", "one"}, Include: "a", Sub: Subscription{Format: "full"}}, nodes, DefaultPolicies(), true)
	if err != nil || report.Filtered != 1 || len(selected) != 1 || selected[0].ID != "one" {
		t.Fatal("filter failed", err)
	}
}
