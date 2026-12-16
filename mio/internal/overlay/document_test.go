package overlay_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/GentleTomZerg/.dotfiles/mio/internal/overlay"
	"gopkg.in/yaml.v3"
)

func ruleList(t *testing.T, policy string) []overlay.Rule {
	t.Helper()
	rules, err := overlay.ParsePolicy(parseYAML(t, policy))
	if err != nil {
		t.Fatalf("parse fixture policy: %v", err)
	}
	return rules
}

func applyYAML(t *testing.T, base, source, policy string) (*yaml.Node, overlay.Report, error) {
	t.Helper()
	var rules []overlay.Rule
	if policy != "" {
		rules = ruleList(t, policy)
	}
	var sourceNode *yaml.Node
	if source != "" {
		sourceNode = parseYAML(t, source)
	}
	return overlay.Apply(parseYAML(t, base), sourceNode, rules)
}

func rootMapping(t *testing.T, doc *yaml.Node) *yaml.Node {
	t.Helper()
	if doc == nil {
		t.Fatal("document is nil")
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 {
		t.Fatalf("document kind=%v content=%d, want one mapping root", doc.Kind, len(doc.Content))
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		t.Fatalf("root kind=%v, want mapping", root.Kind)
	}
	return root
}

func documentText(t *testing.T, doc *yaml.Node) string {
	t.Helper()
	b, err := yaml.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal document: %v", err)
	}
	return string(b)
}

func expectDiagnostics(t *testing.T, err error) overlay.Diagnostics {
	t.Helper()
	if err == nil {
		t.Fatal("Apply succeeded, want diagnostics")
	}
	var ds overlay.Diagnostics
	if !errors.As(err, &ds) {
		t.Fatalf("error type = %T, want Diagnostics: %v", err, err)
	}
	return ds
}

func TestApplyRejectsMalformedDocuments(t *testing.T) {
	cases := []struct {
		name   string
		base   string
		source string
		want   overlay.Reason
	}{
		{
			name: "non-mapping base",
			base: "- a\n- b\n",
			want: overlay.ReasonInvalidDocument,
		},
		{
			name:   "non-mapping source",
			base:   "hosts: {}\n",
			source: "- a\n- b\n",
			want:   overlay.ReasonInvalidDocument,
		},
		{
			name: "duplicate key in base",
			base: "dns: {a: 1, a: 2}\n",
			want: overlay.ReasonDuplicateKey,
		},
		{
			name:   "duplicate key in source",
			base:   "hosts: {}\n",
			source: "dns: {a: 1, a: 2}\n",
			want:   overlay.ReasonDuplicateKey,
		},
		{
			name: "merge key in base",
			base: "defaults: &d {a: 1}\nhosts:\n  <<: *d\n  b: 2\n",
			want: overlay.ReasonUnsupportedMerge,
		},
		{
			name:   "merge key in source",
			base:   "hosts: {}\n",
			source: "defaults: &d {a: 1}\nhosts:\n  <<: *d\n  b: 2\n",
			want:   overlay.ReasonUnsupportedMerge,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc, report, err := applyYAML(t, tc.base, tc.source, "")
			ds := expectDiagnostics(t, err)
			if doc != nil {
				t.Fatalf("document = %v, want nil on error", doc)
			}
			if len(report.Changes) != 0 {
				t.Fatalf("report changes = %+v, want none on fatal document error", report.Changes)
			}
			if len(ds) == 0 || ds[0].Reason != tc.want {
				t.Fatalf("diagnostics = %+v, want reason %s", ds, tc.want)
			}
		})
	}
}

func TestApplyRejectsNilBaseAndAliasCycles(t *testing.T) {
	doc, report, err := overlay.Apply(nil, nil, nil)
	if doc != nil || len(report.Changes) != 0 {
		t.Fatalf("nil base returned doc=%v report=%+v", doc, report)
	}
	ds := expectDiagnostics(t, err)
	if ds[0].Reason != overlay.ReasonInvalidDocument {
		t.Fatalf("nil base reason = %s", ds[0].Reason)
	}

	seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Anchor: "loop"}
	seq.Content = []*yaml.Node{{Kind: yaml.AliasNode, Alias: seq}}
	base := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{
		{Kind: yaml.ScalarNode, Tag: "!!str", Value: "loop"},
		seq,
	}}
	doc, _, err = overlay.Apply(base, nil, nil)
	if doc != nil {
		t.Fatal("alias cycle returned a document")
	}
	ds = expectDiagnostics(t, err)
	if len(ds) == 0 || ds[0].Reason != overlay.ReasonAliasCycle {
		t.Fatalf("alias cycle diagnostics = %+v", ds)
	}

	// A cycle made only of alias nodes is still a cycle.
	a := &yaml.Node{Kind: yaml.AliasNode}
	b := &yaml.Node{Kind: yaml.AliasNode}
	a.Alias = b
	b.Alias = a
	cycleBase := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{
		{Kind: yaml.ScalarNode, Tag: "!!str", Value: "loop"},
		a,
	}}
	doc, _, err = overlay.Apply(cycleBase, nil, nil)
	if doc != nil {
		t.Fatal("alias-only cycle returned a document")
	}
	ds = expectDiagnostics(t, err)
	if len(ds) == 0 || ds[0].Reason != overlay.ReasonAliasCycle {
		t.Fatalf("alias-only cycle diagnostics = %+v", ds)
	}

	// Source documents reject cycles too.
	sourceCycle := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{
		{Kind: yaml.ScalarNode, Tag: "!!str", Value: "loop"},
		seq,
	}}
	doc, _, err = overlay.Apply(parseYAML(t, "hosts: {}\n"), sourceCycle, nil)
	if doc != nil {
		t.Fatal("source alias cycle returned a document")
	}
	ds = expectDiagnostics(t, err)
	if len(ds) == 0 || ds[0].Reason != overlay.ReasonAliasCycle {
		t.Fatalf("source alias cycle diagnostics = %+v", ds)
	}
}

func TestApplyRejectsZeroRule(t *testing.T) {
	doc, report, err := overlay.Apply(parseYAML(t, "hosts: {}\n"), nil, []overlay.Rule{{}})
	ds := expectDiagnostics(t, err)
	if doc != nil {
		t.Fatal("zero rule returned a document")
	}
	if len(ds) != 1 || ds[0].Reason != overlay.ReasonInvalidRule {
		t.Fatalf("diagnostics = %+v", ds)
	}
	if len(report.Changes) != 1 || report.Changes[0].Outcome != overlay.OutcomeFailed {
		t.Fatalf("report = %+v", report.Changes)
	}
}

func TestApplyAcceptsDocumentAndMappingRoots(t *testing.T) {
	baseDoc := parseYAML(t, "hosts:\n  a: 1\n")
	baseMap := baseDoc.Content[0]
	sourceDoc := parseYAML(t, "hosts:\n  b: 2\n")

	doc, _, err := overlay.Apply(baseMap, sourceDoc, ruleList(t, "hosts: merge\n"))
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	root := rootMapping(t, doc)
	if len(root.Content) != 2 {
		t.Fatalf("root keys = %d, want 1", len(root.Content)/2)
	}
}

func TestApplyCopiesBaseAndResolvesAliasesWithoutSharing(t *testing.T) {
	base := parseYAML(t, `
hosts: &shared
  api.example: 10.0.0.1
sniffer: *shared
unknown-upstream-field:
  keep: [one, two]
`)
	before := documentText(t, base)
	doc, report, err := overlay.Apply(base, nil, nil)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if len(report.Changes) != 0 {
		t.Fatalf("report = %+v, want no changes", report)
	}
	if after := documentText(t, base); after != before {
		t.Fatalf("Apply mutated base:\nbefore:\n%s\nafter:\n%s", before, after)
	}

	out := documentText(t, doc)
	if !strings.Contains(out, "unknown-upstream-field:") {
		t.Fatalf("unknown field missing from output:\n%s", out)
	}
	if strings.Contains(out, "&") || strings.Contains(out, "*shared") {
		t.Fatalf("output retained anchors or aliases:\n%s", out)
	}
	var walk func(*yaml.Node)
	walk = func(n *yaml.Node) {
		if n.Anchor != "" || n.Kind == yaml.AliasNode {
			t.Errorf("output contains anchor/alias node: kind=%v anchor=%q", n.Kind, n.Anchor)
		}
		for _, child := range n.Content {
			walk(child)
		}
	}
	walk(doc)
}

func TestApplyStructuralEqualityForLists(t *testing.T) {
	base := `
items:
  - name: a
    ports: [1, 2]
  - name: b
`
	source := `
items:
  - ports: [1, 2]
    name: a       # same mapping, different key order
  - name: c
  - name: a
    ports: [1, 2] # duplicate source entry
`
	doc, report, err := applyYAML(t, base, source, "items: merge\n")
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	out := documentText(t, doc)
	want := `items:
    - ports:
        - 1
        - 2
      name: a
    - name: c
    - name: b
`
	if out != want {
		t.Fatalf("output:\n%s\nwant:\n%s", out, want)
	}
	change := report.Changes[0]
	if change.Outcome != overlay.OutcomeApplied || change.Mode != overlay.Merge {
		t.Fatalf("change = %+v", change)
	}
	if change.Counts.Duplicates != 2 {
		t.Errorf("duplicates = %d, want 2 (source duplicate and local duplicate of source)", change.Counts.Duplicates)
	}
	if change.Counts.Added != 2 {
		t.Errorf("added = %d, want 2 source entries placed first", change.Counts.Added)
	}
}

func TestApplyListEqualityDistinguishesScalarTypes(t *testing.T) {
	doc, _, err := applyYAML(t, "items: [\"1\", 2]\n", "items: [1]\n", "items: merge\n")
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	var root struct {
		Items []any `yaml:"items"`
	}
	if err := yaml.Unmarshal([]byte(documentText(t, doc)), &root); err != nil {
		t.Fatalf("decode output: %v", err)
	}
	if len(root.Items) != 3 {
		t.Fatalf("items = %#v, want three distinct values", root.Items)
	}
	if root.Items[0] != 1 || root.Items[1] != "1" || root.Items[2] != 2 {
		t.Fatalf("items order = %#v", root.Items)
	}
}
