package overlay_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/GentleTomZerg/.dotfiles/mio/internal/overlay"
	"gopkg.in/yaml.v3"
)

func parseYAML(t *testing.T, text string) *yaml.Node {
	t.Helper()
	var node yaml.Node
	if err := yaml.Unmarshal([]byte(text), &node); err != nil {
		t.Fatalf("parse fixture YAML: %v", err)
	}
	return &node
}

func TestParsePolicyAcceptsShortAndLongRules(t *testing.T) {
	policy := parseYAML(t, `
'dns.nameserver-policy.+\.example\.com': replace
'back\\slash': merge
hosts:
  mode: merge
  required: true
dns.nameserver: merge
`)
	rules, err := overlay.ParsePolicy(policy)
	if err != nil {
		t.Fatalf("ParsePolicy returned error: %v", err)
	}
	if len(rules) != 4 {
		t.Fatalf("got %d rules, want 4", len(rules))
	}

	got := make([][]string, len(rules))
	for i, rule := range rules {
		got[i] = rule.Path()
	}
	want := [][]string{
		{"dns", "nameserver-policy", "+.example.com"},
		{"back\\slash"},
		{"hosts"},
		{"dns", "nameserver"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("paths = %#v, want %#v", got, want)
	}

	if rules[0].Display() != `dns.nameserver-policy.+\.example\.com` {
		t.Errorf("display = %q", rules[0].Display())
	}
	if rules[0].Mode() != overlay.Replace || rules[0].Required() {
		t.Errorf("rule 0 = %v required=%v", rules[0].Mode(), rules[0].Required())
	}
	if rules[2].Mode() != overlay.Merge || !rules[2].Required() {
		t.Errorf("rule 2 = %v required=%v", rules[2].Mode(), rules[2].Required())
	}
	if rules[0].Position().Line == 0 {
		t.Errorf("rule 0 position missing: %+v", rules[0].Position())
	}

	// Callers must not be able to mutate validated rules through Path.
	got[0][0] = "mutated"
	if rules[0].Path()[0] != "dns" {
		t.Errorf("Path returned mutable backing storage")
	}
}

func TestParsePolicyAcceptsNilAndEmptyMapping(t *testing.T) {
	rules, err := overlay.ParsePolicy(nil)
	if err != nil || len(rules) != 0 {
		t.Fatalf("nil policy = %v, %v; want no rules, nil", rules, err)
	}
	rules, err = overlay.ParsePolicy(parseYAML(t, "{}"))
	if err != nil || len(rules) != 0 {
		t.Fatalf("empty policy = %v, %v; want no rules, nil", rules, err)
	}
}

func TestParsePolicyRejectsInvalidPaths(t *testing.T) {
	cases := []struct {
		name string
		path string
		want overlay.Reason
	}{
		{name: "empty", path: "", want: overlay.ReasonEmptyPath},
		{name: "leading dot", path: ".dns", want: overlay.ReasonEmptySegment},
		{name: "trailing dot", path: "dns.", want: overlay.ReasonEmptySegment},
		{name: "double dot", path: "dns..nameserver", want: overlay.ReasonEmptySegment},
		{name: "unknown escape", path: `bad\q`, want: overlay.ReasonInvalidEscape},
		{name: "dangling escape", path: `bad\`, want: overlay.ReasonDanglingEscape},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			policy := parseYAML(t, "'"+tc.path+"': merge\n")
			_, err := overlay.ParsePolicy(policy)
			if err == nil {
				t.Fatal("ParsePolicy succeeded, want diagnostic")
			}
			var ds overlay.Diagnostics
			if !errors.As(err, &ds) {
				t.Fatalf("error type = %T, want Diagnostics", err)
			}
			if len(ds) != 1 || ds[0].Reason != tc.want {
				t.Fatalf("diagnostics = %+v, want reason %s", ds, tc.want)
			}
			if ds[0].Position.Line == 0 {
				t.Errorf("diagnostic position missing: %+v", ds[0])
			}
		})
	}
}

func TestParsePolicyRejectsDuplicateAndOverlappingPaths(t *testing.T) {
	cases := []struct {
		name string
		body string
		want overlay.Reason
	}{
		{
			name: "duplicate decoded path",
			body: "dns: merge\n'dns': replace\n",
			want: overlay.ReasonDuplicatePath,
		},
		{
			name: "duplicate raw key",
			body: "dns: merge\ndns: replace\n",
			want: overlay.ReasonDuplicatePath,
		},
		{
			name: "ancestor and descendant",
			body: "dns: merge\ndns.nameserver: replace\n",
			want: overlay.ReasonPathOverlap,
		},
		{
			name: "overlap in opposite order",
			body: "dns.nameserver: replace\ndns: merge\n",
			want: overlay.ReasonPathOverlap,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := overlay.ParsePolicy(parseYAML(t, tc.body))
			var ds overlay.Diagnostics
			if !errors.As(err, &ds) {
				t.Fatalf("error = %v (%T), want Diagnostics", err, err)
			}
			if len(ds) != 1 || ds[0].Reason != tc.want {
				t.Fatalf("diagnostics = %+v, want reason %s", ds, tc.want)
			}
		})
	}

	rules, err := overlay.ParsePolicy(parseYAML(t, "dns: merge\ndns2: replace\n"))
	if err != nil || len(rules) != 2 {
		t.Fatalf("independent names = %v, %v; want 2 rules", rules, err)
	}
}

func TestParsePolicyRejectsInvalidRuleForms(t *testing.T) {
	cases := []struct {
		name string
		body string
		want overlay.Reason
	}{
		{name: "unknown mode", body: "hosts: union\n", want: overlay.ReasonInvalidMode},
		{name: "non-string mode", body: "hosts: 3\n", want: overlay.ReasonInvalidMode},
		{name: "empty rule map", body: "hosts: {}\n", want: overlay.ReasonInvalidRule},
		{name: "missing mode", body: "hosts: {required: true}\n", want: overlay.ReasonInvalidRule},
		{name: "unknown field", body: "hosts: {mode: merge, to: dns}\n", want: overlay.ReasonUnknownField},
		{name: "non-boolean required", body: "hosts: {mode: merge, required: yes}\n", want: overlay.ReasonInvalidRequired},
		{name: "duplicate field", body: "hosts: {mode: merge, mode: replace}\n", want: overlay.ReasonDuplicateField},
		{name: "non-string key", body: "3: merge\n", want: overlay.ReasonInvalidKey},
		{name: "policy not mapping", body: "- hosts\n", want: overlay.ReasonInvalidPolicy},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := overlay.ParsePolicy(parseYAML(t, tc.body))
			var ds overlay.Diagnostics
			if !errors.As(err, &ds) {
				t.Fatalf("error = %v (%T), want Diagnostics", err, err)
			}
			if len(ds) == 0 || ds[0].Reason != tc.want {
				t.Fatalf("diagnostics = %+v, want reason %s", ds, tc.want)
			}
		})
	}
}

func TestParsePolicyAccumulatesDiagnostics(t *testing.T) {
	policy := parseYAML(t, `
bad\q: merge
hosts: {mode: bogus, nope: true}
dns: merge
dns.nameserver: replace
`)
	_, err := overlay.ParsePolicy(policy)
	var ds overlay.Diagnostics
	if !errors.As(err, &ds) {
		t.Fatalf("error = %v (%T), want Diagnostics", err, err)
	}
	if len(ds) < 4 {
		t.Fatalf("got %d diagnostics, want accumulated failures: %+v", len(ds), ds)
	}
}
