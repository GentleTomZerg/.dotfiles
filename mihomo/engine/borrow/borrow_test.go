package borrow_test

import (
	"reflect"
	"testing"

	"gopkg.in/yaml.v3"

	"mio/borrow"
)

func overlayMap(t *testing.T, doc []byte) map[string]any {
	t.Helper()
	var out map[string]any
	if err := yaml.Unmarshal(doc, &out); err != nil {
		t.Fatalf("overlay is not valid YAML: %v\n%s", err, doc)
	}
	return out
}

func TestPlanUnionOfListsCacheFirstDeduped(t *testing.T) {
	res, err := borrow.Plan(borrow.Request{
		Base: []byte(`
dns:
  nameserver:
    - https://doh.pub/dns-query
    - https://dns.alidns.com/dns-query
`),
		Cache: []byte(`
dns:
  nameserver:
    - https://airport-a.invalid/api-query
    - https://doh.pub/dns-query
`),
		Spec: []byte(`
borrow:
  default:
    dns.nameserver: union
`),
		Provider: "a",
		Known:    []string{"a"},
	})
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	if res.Level != borrow.LevelDefault {
		t.Errorf("level = %q, want %q", res.Level, borrow.LevelDefault)
	}
	if len(res.Warnings) != 0 {
		t.Errorf("warnings = %v, want none", res.Warnings)
	}
	want := map[string]any{
		"dns": map[string]any{
			"nameserver": []any{
				"https://airport-a.invalid/api-query",
				"https://doh.pub/dns-query",
				"https://dns.alidns.com/dns-query",
			},
		},
	}
	if got := overlayMap(t, res.Overlay); !reflect.DeepEqual(got, want) {
		t.Errorf("overlay = %#v\nwant %#v", got, want)
	}
}
