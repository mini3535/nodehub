package panel

import (
	"nodehub/internal/catalog"
	"testing"
)

func TestImportSelectionIsPerEntry(t *testing.T) {
	s, err := NewStore(Options{Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	input := "\n\nproxies: [{name: first, type: socks5, server: first.example.invalid, port: 1}, {name: second, type: socks5, server: second.example.invalid, port: 2}]"
	rows, err := catalog.ParseImport(input, nil)
	if err != nil || len(rows) != 2 || rows[0].Line != 3 || rows[1].Line != 3 || rows[0].Index == rows[1].Index {
		t.Fatal("source locations and selection IDs", err)
	}
	for _, indices := range [][]int{{1, 1}, {1, 3}, {0}, {-1}, nil} {
		if _, err = s.action("import/apply", Request{Rev: s.read().Rev, Text: input, Indices: indices}); err == nil {
			t.Fatalf("accepted selection %v", indices)
		}
	}
	if _, err = s.action("import/apply", Request{Rev: s.read().Rev, Text: input, Indices: []int{2}}); err != nil {
		t.Fatal(err)
	}
	d := s.read()
	if len(d.Nodes) != 1 || d.Nodes[0].Name != "second" {
		t.Fatal("unselected item imported")
	}
	if _, err = s.action("nodes/assign", Request{Rev: d.Rev, ID: d.Nodes[0].ID}); err != nil {
		t.Fatal(err)
	}
	if s.read().Nodes[0].Groups == nil {
		t.Fatal("null group list")
	}
	for _, op := range []string{"servers/delete", "policies/delete", "groups/delete", "nodes/assign"} {
		if _, err = s.action(op, Request{Rev: s.read().Rev, ID: "unknown"}); err == nil {
			t.Fatal(op)
		}
	}
}

func TestURLValidation(t *testing.T) {
	for _, good := range []string{"", "https://example.org", "http://127.0.0.1:8787", "http://[::1]", "https://sub.example.org:443"} {
		if !ValidPublicURL(good) {
			t.Error(good)
		}
	}
	for _, bad := range []string{"http://example.org", "https://sub.example.org#", "https://sub.example.org?x=y", "https://user@example.org", "https://sub.example.org/path", "https://:443", "https://example.org:65536", "https://example.org:0", "https://example.org:"} {
		if ValidPublicURL(bad) {
			t.Error(bad)
		}
	}
}
