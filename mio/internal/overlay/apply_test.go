package overlay_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/GentleTomZerg/.dotfiles/mio/internal/overlay"
	"gopkg.in/yaml.v3"
)

func decodeMap(t *testing.T, doc *yaml.Node) map[string]any {
	t.Helper()
	var out map[string]any
	if err := yaml.Unmarshal([]byte(documentText(t, doc)), &out); err != nil {
		t.Fatalf("decode output: %v", err)
	}
	return out
}

func TestApplyEscapedPathKeysTargetLiteralDotsAndBackslashes(t *testing.T) {
	base := `
"literal.dot": old
"back\\slash": 1
`
	source := `
"literal.dot": new
"back\\slash": 2
`
	policy := `
'literal\.dot': replace
'back\\slash': replace
`
	doc, report, err := applyYAML(t, base, source, policy)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	out := decodeMap(t, doc)
	if out["literal.dot"] != "new" || out["back\\slash"] != 2 {
		t.Fatalf("output = %#v", out)
	}
	if len(report.Changes) != 2 || report.Changes[0].Path != `literal\.dot` || report.Changes[1].Path != `back\\slash` {
		t.Fatalf("report = %+v", report.Changes)
	}
}

func TestApplyUsabilitySkippedAndRequired(t *testing.T) {
	cases := []struct {
		name            string
		source          string
		optional        overlay.Reason
		optionalOutcome overlay.Outcome
	}{
		{name: "missing", source: "other: 1\n", optional: overlay.ReasonMissing, optionalOutcome: overlay.OutcomeSkipped},
		{name: "null", source: "hosts: null\n", optional: overlay.ReasonNull, optionalOutcome: overlay.OutcomeSkipped},
		{name: "empty mapping", source: "hosts: {}\n", optional: overlay.ReasonEmptyCollection, optionalOutcome: overlay.OutcomeWarning},
		{name: "empty sequence", source: "hosts: []\n", optional: overlay.ReasonEmptyCollection, optionalOutcome: overlay.OutcomeWarning},
	}
	for _, tc := range cases {
		t.Run(tc.name+" optional", func(t *testing.T) {
			doc, report, err := applyYAML(t, "hosts:\n  local: 1\n", tc.source, "hosts: merge\n")
			if err != nil {
				t.Fatalf("Apply: %v", err)
			}
			if len(report.Changes) != 1 {
				t.Fatalf("changes = %+v", report.Changes)
			}
			change := report.Changes[0]
			if change.Outcome != tc.optionalOutcome || change.Reason != tc.optional {
				t.Fatalf("change = %+v, want %s %s", change, tc.optionalOutcome, tc.optional)
			}
			if got := decodeMap(t, doc)["hosts"]; !reflect.DeepEqual(got, map[string]any{"local": 1}) {
				t.Fatalf("local data not preserved: %#v", got)
			}
		})
		t.Run(tc.name+" required", func(t *testing.T) {
			doc, report, err := applyYAML(t, "hosts:\n  local: 1\n", tc.source, "hosts:\n  mode: merge\n  required: true\n")
			ds := expectDiagnostics(t, err)
			if doc != nil {
				t.Fatal("required failure returned a document")
			}
			change := report.Changes[0]
			if change.Outcome != overlay.OutcomeFailed || change.Reason != tc.optional || !change.Required {
				t.Fatalf("change = %+v", change)
			}
			if len(ds) != 1 || ds[0].Reason != tc.optional || ds[0].Path != "hosts" {
				t.Fatalf("diagnostics = %+v", ds)
			}
		})
	}
}

func TestApplyEmptyStringScalarIsUsable(t *testing.T) {
	doc, report, err := applyYAML(t, "hostname: old\n", "hostname: \"\"\n", "hostname:\n  mode: replace\n  required: true\n")
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if _, ok := decodeMap(t, doc)["hostname"].(string); !ok {
		t.Fatalf("hostname = %#v, want empty string", decodeMap(t, doc)["hostname"])
	}
	if report.Changes[0].Outcome != overlay.OutcomeApplied {
		t.Fatalf("change = %+v", report.Changes[0])
	}
}

func TestApplyRejectsScalarMergeUnconditionally(t *testing.T) {
	doc, report, err := applyYAML(t, "hostname: old\n", "hostname: new\n", "hostname: merge\n")
	ds := expectDiagnostics(t, err)
	if doc != nil {
		t.Fatal("scalar merge returned a document")
	}
	if len(ds) != 1 || ds[0].Reason != overlay.ReasonScalarMerge {
		t.Fatalf("diagnostics = %+v", ds)
	}
	change := report.Changes[0]
	if change.Outcome != overlay.OutcomeFailed || change.Reason != overlay.ReasonScalarMerge || change.Required {
		t.Fatalf("change = %+v", change)
	}
}

func TestApplyRejectsNonMappingLocalParentUnconditionally(t *testing.T) {
	doc, report, err := applyYAML(t, "dns: 127.0.0.1:53\n", "dns:\n  nameserver: [1.1.1.1]\n", "dns.nameserver: replace\n")
	ds := expectDiagnostics(t, err)
	if doc != nil {
		t.Fatal("non-mapping parent returned a document")
	}
	if len(ds) != 1 || ds[0].Reason != overlay.ReasonNonMappingParent {
		t.Fatalf("diagnostics = %+v", ds)
	}
	change := report.Changes[0]
	if change.Outcome != overlay.OutcomeFailed || change.Reason != overlay.ReasonNonMappingParent {
		t.Fatalf("change = %+v", change)
	}
}

func TestApplyIncompatibleSourceAndKind(t *testing.T) {
	t.Run("source intermediate non-mapping optional", func(t *testing.T) {
		doc, report, err := applyYAML(t,
			"dns:\n  nameserver: [100.100.100.100]\n",
			"dns: misconfigured\n",
			"dns.nameserver: merge\n")
		if err != nil {
			t.Fatalf("Apply: %v", err)
		}
		change := report.Changes[0]
		if change.Outcome != overlay.OutcomeWarning || change.Reason != overlay.ReasonIncompatibleSource {
			t.Fatalf("change = %+v", change)
		}
		if got := decodeMap(t, doc)["dns"].(map[string]any)["nameserver"]; !reflect.DeepEqual(got, []any{"100.100.100.100"}) {
			t.Fatalf("local data changed: %#v", got)
		}
	})
	t.Run("source intermediate non-mapping required", func(t *testing.T) {
		doc, report, err := applyYAML(t,
			"dns:\n  nameserver: [100.100.100.100]\n",
			"dns: misconfigured\n",
			"dns.nameserver:\n  mode: merge\n  required: true\n")
		ds := expectDiagnostics(t, err)
		if doc != nil {
			t.Fatal("required incompatible source returned document")
		}
		if report.Changes[0].Outcome != overlay.OutcomeFailed || report.Changes[0].Reason != overlay.ReasonIncompatibleSource {
			t.Fatalf("change = %+v", report.Changes[0])
		}
		if len(ds) != 1 || ds[0].Reason != overlay.ReasonIncompatibleSource {
			t.Fatalf("diagnostics = %+v", ds)
		}
	})
	t.Run("top-level kind mismatch optional preserves local", func(t *testing.T) {
		doc, report, err := applyYAML(t,
			"hosts:\n  local: 1\n",
			"hosts: [remote]\n",
			"hosts: merge\n")
		if err != nil {
			t.Fatalf("Apply: %v", err)
		}
		change := report.Changes[0]
		if change.Outcome != overlay.OutcomeWarning || change.Reason != overlay.ReasonIncompatibleKind {
			t.Fatalf("change = %+v", change)
		}
		if got := decodeMap(t, doc)["hosts"]; !reflect.DeepEqual(got, map[string]any{"local": 1}) {
			t.Fatalf("local data changed: %#v", got)
		}
	})
	t.Run("top-level kind mismatch required fails", func(t *testing.T) {
		doc, report, err := applyYAML(t,
			"hosts:\n  local: 1\n",
			"hosts: [remote]\n",
			"hosts:\n  mode: merge\n  required: true\n")
		ds := expectDiagnostics(t, err)
		if doc != nil {
			t.Fatal("required incompatible kind returned document")
		}
		if report.Changes[0].Outcome != overlay.OutcomeFailed || report.Changes[0].Reason != overlay.ReasonIncompatibleKind {
			t.Fatalf("change = %+v", report.Changes[0])
		}
		if len(ds) != 1 || ds[0].Reason != overlay.ReasonIncompatibleKind {
			t.Fatalf("diagnostics = %+v", ds)
		}
	})
}

func TestApplyReplaceDropsLocalDescendants(t *testing.T) {
	doc, report, err := applyYAML(t,
		"dns:\n  nameserver: [100.100.100.100]\n  fake-ip-filter: [local]\n  local-only: true\n  listen: 127.0.0.1:7874\n",
		"dns:\n  nameserver: [8.8.8.8]\n",
		"dns: replace\n")
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	want := map[string]any{
		"dns": map[string]any{"nameserver": []any{"8.8.8.8"}},
	}
	if got := decodeMap(t, doc); !reflect.DeepEqual(got, want) {
		t.Fatalf("output = %#v, want %#v", got, want)
	}
	change := report.Changes[0]
	if change.Outcome != overlay.OutcomeApplied || change.Counts.Replaced != 1 {
		t.Fatalf("change = %+v", change)
	}
}

func TestApplyMergeWorkedExample(t *testing.T) {
	base := `
dns:
  nameserver-policy: {"+.ts.net": 100.100.100.100}
  fake-ip-filter: ["+.lan", "+.local"]
  listen: "127.0.0.1:7874"
`
	source := `
dns:
  nameserver-policy: {"+.ts.net": 8.8.8.8, "+.work": 1.1.1.1}
  fake-ip-filter: ["+.local", "+.work"]
`
	doc, report, err := applyYAML(t, base, source, "dns: merge\n")
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	want := map[string]any{
		"dns": map[string]any{
			"nameserver-policy": map[string]any{
				"+.ts.net": "100.100.100.100",
				"+.work":   "1.1.1.1",
			},
			"fake-ip-filter": []any{"+.local", "+.work", "+.lan"},
			"listen":         "127.0.0.1:7874",
		},
	}
	if got := decodeMap(t, doc); !reflect.DeepEqual(got, want) {
		t.Fatalf("output = %#v\nwant = %#v", got, want)
	}
	change := report.Changes[0]
	if change.Outcome != overlay.OutcomeApplied {
		t.Fatalf("change = %+v", change)
	}
	if change.Counts.KeptLocal != 1 {
		t.Errorf("kept local = %d, want 1", change.Counts.KeptLocal)
	}
	if change.Counts.Duplicates != 1 {
		t.Errorf("duplicates = %d, want 1", change.Counts.Duplicates)
	}
}

func TestApplyNestedKindConflictsRetainLocalBranch(t *testing.T) {
	base := `
hosts:
  nested:
    keep: local
  kind: scalar-local
  only-local: 1
`
	source := `
hosts:
  nested:
    keep: remote
    added: 2
  kind:
    nested: remote
  only-remote: 3
`

	t.Run("optional reports conflict and keeps partial merge", func(t *testing.T) {
		doc, report, err := applyYAML(t, base, source, "hosts: merge\n")
		if err != nil {
			t.Fatalf("Apply: %v", err)
		}
		want := map[string]any{
			"hosts": map[string]any{
				"nested":      map[string]any{"keep": "local", "added": 2},
				"kind":        "scalar-local",
				"only-local":  1,
				"only-remote": 3,
			},
		}
		if got := decodeMap(t, doc); !reflect.DeepEqual(got, want) {
			t.Fatalf("output = %#v\nwant %#v", got, want)
		}
		change := report.Changes[0]
		if change.Outcome != overlay.OutcomeWarning || change.Reason != overlay.ReasonIncompatibleKind {
			t.Fatalf("change = %+v", change)
		}
		wantConflict := overlay.Conflict{Path: "hosts.kind", Reason: overlay.ReasonIncompatibleKind}
		if !reflect.DeepEqual(change.Conflicts, []overlay.Conflict{wantConflict}) {
			t.Fatalf("conflicts = %+v", change.Conflicts)
		}
		if change.Counts.Conflicts != 1 {
			t.Fatalf("counts = %+v", change.Counts)
		}
	})

	t.Run("required fails and returns no document", func(t *testing.T) {
		doc, report, err := applyYAML(t, base, source, "hosts:\n  mode: merge\n  required: true\n")
		ds := expectDiagnostics(t, err)
		if doc != nil {
			t.Fatal("required conflict returned a document")
		}
		change := report.Changes[0]
		if change.Outcome != overlay.OutcomeFailed || change.Reason != overlay.ReasonIncompatibleKind {
			t.Fatalf("change = %+v", change)
		}
		if len(change.Conflicts) != 1 || change.Conflicts[0].Path != "hosts.kind" {
			t.Fatalf("conflicts = %+v", change.Conflicts)
		}
		if len(ds) != 1 || ds[0].Reason != overlay.ReasonIncompatibleKind {
			t.Fatalf("diagnostics = %+v", ds)
		}
	})
}

func TestApplyRequiredMergeSucceedsWithoutAdditions(t *testing.T) {
	doc, report, err := applyYAML(t,
		"hosts:\n  a: 1\n",
		"hosts:\n  a: 2\n",
		"hosts:\n  mode: merge\n  required: true\n")
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if got := decodeMap(t, doc); !reflect.DeepEqual(got, map[string]any{"hosts": map[string]any{"a": 1}}) {
		t.Fatalf("output = %#v", got)
	}
	change := report.Changes[0]
	if change.Outcome != overlay.OutcomeApplied || change.Counts.Added != 0 || change.Counts.KeptLocal != 1 {
		t.Fatalf("change = %+v", change)
	}
}

func TestApplyCreatesOnlyNeededParentsWhenDestinationAbsent(t *testing.T) {
	doc, report, err := applyYAML(t,
		"{}\n",
		"dns:\n  nameserver: [1.1.1.1]\n  other: ignored\n",
		"dns.nameserver: replace\n")
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	want := map[string]any{
		"dns": map[string]any{"nameserver": []any{"1.1.1.1"}},
	}
	if got := decodeMap(t, doc); !reflect.DeepEqual(got, want) {
		t.Fatalf("output = %#v, want %#v", got, want)
	}
	change := report.Changes[0]
	if change.Outcome != overlay.OutcomeApplied || change.Counts.Added != 2 {
		t.Fatalf("change = %+v, want added parent mapping and value", change)
	}
}

func TestApplyAccumulatesRuleErrorsAndKeepsReportOrder(t *testing.T) {
	base := `
hosts:
  a: 1
dns:
  nameserver: [100.100.100.100]
sniffer:
  enable: true
`
	source := `
hosts:
  b: 2
sniffer:
  sniff:
    HTTP: 80
`
	policy := `
hosts: merge
dns:
  mode: replace
  required: true
sniffer: merge
`
	baseNode := parseYAML(t, base)
	sourceNode := parseYAML(t, source)
	rules := ruleList(t, policy)
	baseBefore := documentText(t, baseNode)
	sourceBefore := documentText(t, sourceNode)

	doc, report, err := overlay.Apply(baseNode, sourceNode, rules)
	ds := expectDiagnostics(t, err)
	if doc != nil {
		t.Fatal("failed Apply returned a document")
	}
	if len(ds) != 1 || ds[0].Path != "dns" || ds[0].Reason != overlay.ReasonMissing {
		t.Fatalf("diagnostics = %+v", ds)
	}
	if len(report.Changes) != 3 {
		t.Fatalf("changes = %+v, want 3 evaluated rules", report.Changes)
	}
	wantOutcomes := []overlay.Outcome{overlay.OutcomeApplied, overlay.OutcomeFailed, overlay.OutcomeApplied}
	for i, want := range wantOutcomes {
		if report.Changes[i].Outcome != want {
			t.Errorf("change %d = %+v, want outcome %s", i, report.Changes[i], want)
		}
	}
	if report.Changes[0].Path != "hosts" || report.Changes[1].Path != "dns" || report.Changes[2].Path != "sniffer" {
		t.Fatalf("report order = %+v", report.Changes)
	}
	if documentText(t, baseNode) != baseBefore || documentText(t, sourceNode) != sourceBefore {
		t.Fatal("Apply mutated input documents")
	}
}

func TestApplyDoesNotLeakValuesInReportsOrErrors(t *testing.T) {
	const (
		secretA = "TOP-SECRET-VALUE-A"
		secretB = "TOP-SECRET-VALUE-B"
	)
	base := fmt.Sprintf("hosts:\n  token: %s\n  local: 1\n", secretA)
	source := fmt.Sprintf("hosts:\n  token: %s\n", secretB)
	policy := "hosts: merge\nother:\n  mode: replace\n  required: true\n"
	doc, report, err := applyYAML(t, base, source, policy)
	if doc != nil {
		t.Fatal("failed Apply returned a document")
	}
	text := err.Error() + fmt.Sprintf("%+v", report)
	if strings.Contains(text, secretA) || strings.Contains(text, secretB) {
		t.Fatalf("secret leaked into diagnostics or report:\n%s", text)
	}
}

func TestApplyIsDeterministic(t *testing.T) {
	base := "hosts:\n  z: 1\n  a: 2\nitems: [a, b]\n"
	source := "hosts:\n  m: 3\n  a: 4\nitems: [b, c]\n"
	policy := "hosts: merge\nitems: merge\n"
	doc1, report1, err := applyYAML(t, base, source, policy)
	if err != nil {
		t.Fatalf("Apply 1: %v", err)
	}
	doc2, report2, err := applyYAML(t, base, source, policy)
	if err != nil {
		t.Fatalf("Apply 2: %v", err)
	}
	if documentText(t, doc1) != documentText(t, doc2) {
		t.Fatalf("outputs differ:\n%s\n%s", documentText(t, doc1), documentText(t, doc2))
	}
	if !reflect.DeepEqual(report1, report2) {
		t.Fatalf("reports differ:\n%+v\n%+v", report1, report2)
	}
}

func TestApplyMergesAliasedSourceValuesAndKeepsInputsImmutable(t *testing.T) {
	source := parseYAML(t, `
hosts: &shared
  b: 2
other: *shared
`)
	before := documentText(t, source)
	base := parseYAML(t, "hosts:\n  a: 1\n")
	doc, _, err := overlay.Apply(base, source, ruleList(t, "hosts: merge\n"))
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if got := decodeMap(t, doc); !reflect.DeepEqual(got, map[string]any{"hosts": map[string]any{"a": 1, "b": 2}}) {
		t.Fatalf("output = %#v", got)
	}
	if documentText(t, source) != before {
		t.Fatal("Apply mutated source document")
	}
}

func TestApplyListEqualityUsesParsedScalarValues(t *testing.T) {
	doc, report, err := applyYAML(t, "items: [16, true]\n", "items: [0x10, True]\n", "items: merge\n")
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	var root struct {
		Items []any `yaml:"items"`
	}
	if err := yaml.Unmarshal([]byte(documentText(t, doc)), &root); err != nil {
		t.Fatalf("decode output: %v", err)
	}
	if len(root.Items) != 2 || root.Items[0] != 16 || root.Items[1] != true {
		t.Fatalf("items = %#v, want source entries kept first", root.Items)
	}
	if report.Changes[0].Counts.Duplicates != 2 {
		t.Fatalf("duplicates = %d, want 2", report.Changes[0].Counts.Duplicates)
	}
}

func TestApplyNilSourceSkipsOrFailsByRequired(t *testing.T) {
	doc, report, err := applyYAML(t, "hosts:\n  local: 1\n", "", "hosts: merge\n")
	if err != nil {
		t.Fatalf("optional nil source: %v", err)
	}
	if report.Changes[0].Outcome != overlay.OutcomeSkipped || report.Changes[0].Reason != overlay.ReasonMissing {
		t.Fatalf("optional nil source change = %+v", report.Changes[0])
	}
	if got := decodeMap(t, doc)["hosts"]; !reflect.DeepEqual(got, map[string]any{"local": 1}) {
		t.Fatalf("local data changed: %#v", got)
	}

	doc, report, err = applyYAML(t, "hosts:\n  local: 1\n", "", "hosts:\n  mode: merge\n  required: true\n")
	ds := expectDiagnostics(t, err)
	if doc != nil {
		t.Fatal("required nil source returned a document")
	}
	if len(ds) != 1 || ds[0].Reason != overlay.ReasonMissing {
		t.Fatalf("diagnostics = %+v", ds)
	}
	if report.Changes[0].Outcome != overlay.OutcomeFailed {
		t.Fatalf("required nil source change = %+v", report.Changes[0])
	}
}
