package borrow_test

import (
	"reflect"
	"strings"
	"testing"

	"mio/borrow"
)

func TestPlanLongFormRelocatesValue(t *testing.T) {
	res := plan(t, `
borrow:
  default:
    dns.nameserver:
      mode: replace
      to: dns.proxy-server-nameserver
`, "a", "a")
	want := map[string]any{"dns": map[string]any{"proxy-server-nameserver": []any{
		"https://airport-a.invalid/api-query",
		"https://doh.pub/dns-query",
	}}}
	if got := overlayMap(t, res.Overlay); !reflect.DeepEqual(got, want) {
		t.Errorf("overlay = %#v\nwant %#v", got, want)
	}
}

func TestPlanLongFormUnionMergesAgainstBaseAtDestination(t *testing.T) {
	res, err := borrow.Plan(borrow.Request{
		Base: []byte(`
dns:
  proxy-server-nameserver:
    - https://base.invalid/dns-query
  nameserver:
    - https://doh.pub/dns-query
`),
		Cache: []byte(providerA),
		Spec: []byte(`
borrow:
  default:
    dns.nameserver:
      mode: union
      to: dns.proxy-server-nameserver
`),
		Provider: "a",
		Known:    []string{"a"},
	})
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	got := overlayMap(t, res.Overlay)
	want := map[string]any{"dns": map[string]any{"proxy-server-nameserver": []any{
		"https://airport-a.invalid/api-query",
		"https://doh.pub/dns-query",
		"https://base.invalid/dns-query",
	}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("overlay = %#v\nwant %#v", got, want)
	}
}

func TestPlanYAMLMergeConstructsCompleteRuleAndExplicitWins(t *testing.T) {
	res := plan(t, `
borrow:
  default: &default
    hosts: union
    dns.nameserver: replace
  e-ix-2:
    <<: *default
    dns.nameserver: union
    dns.use-hosts: replace
`, "e-ix-2", "e-ix-2")
	if res.Level != borrow.LevelProvider {
		t.Errorf("level = %q, want provider", res.Level)
	}
	got := overlayMap(t, res.Overlay)
	if got["hosts"] == nil {
		t.Errorf("merged hosts missing: %#v", got)
	}
	if got["dns"].(map[string]any)["use-hosts"] != true {
		t.Errorf("use-hosts = %#v", got["dns"])
	}
	wantNS := []any{
		"https://airport-a.invalid/api-query",
		"https://doh.pub/dns-query",
		"https://dns.alidns.com/dns-query",
	}
	if ns := got["dns"].(map[string]any)["nameserver"]; !reflect.DeepEqual(ns, wantNS) {
		t.Errorf("explicit override did not win over merge: nameserver = %#v", ns)
	}
}

func TestPlanBlockAliasCopiesRule(t *testing.T) {
	res := plan(t, `
borrow:
  default: &rule
    hosts: union
  a: *rule
`, "a", "a")
	if res.Level != borrow.LevelProvider {
		t.Errorf("level = %q, want provider", res.Level)
	}
	got := overlayMap(t, res.Overlay)
	if got["hosts"] == nil {
		t.Errorf("hosts missing: %#v", got)
	}
}

func TestValidateMergeOverrideIsNotDuplicate(t *testing.T) {
	err := borrow.Validate([]byte(`
borrow:
  default: &default
    hosts: union
    dns.nameserver: replace
  a:
    <<: *default
    dns.nameserver: union
`), []string{"a"})
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
}

func TestValidateUnknownLongFormKeyIsRejected(t *testing.T) {
	err := borrow.Validate([]byte(`
borrow:
  default:
    hosts:
      mode: union
      filter: ["*.local"]
`), []string{"a"})
	if got := errText(t, err); !strings.Contains(got, "unknown key filter for path hosts (borrow default)") {
		t.Errorf("error = %q", got)
	}
}

func TestValidateLongFormMissingModeIsRejected(t *testing.T) {
	err := borrow.Validate([]byte(`
borrow:
  default:
    hosts:
      to: dns.somewhere
`), []string{"a"})
	if got := errText(t, err); !strings.Contains(got, "unknown mode <missing> for path hosts (borrow default)") {
		t.Errorf("error = %q", got)
	}
}

func TestValidateLongFormEmptyToIsRejected(t *testing.T) {
	err := borrow.Validate([]byte(`
borrow:
  default:
    hosts:
      mode: union
      to: ""
`), []string{"a"})
	if got := errText(t, err); !strings.Contains(got, "to for path hosts must be a non-empty string (borrow default)") {
		t.Errorf("error = %q", got)
	}
}

func TestValidateCollectsErrorsFromAllBlocks(t *testing.T) {
	err := borrow.Validate([]byte(`
borrow:
  default:
    hosts: bad1
  a:
    other: bad2
`), []string{"a"})
	got := errText(t, err)
	if !strings.Contains(got, "unknown mode bad1 for path hosts (borrow default)") {
		t.Errorf("error = %q", got)
	}
	if !strings.Contains(got, "unknown mode bad2 for path other (borrow a)") {
		t.Errorf("error = %q", got)
	}
}

func TestValidateLongFormNonStringToIsRejected(t *testing.T) {
	err := borrow.Validate([]byte(`
borrow:
  default:
    hosts:
      mode: union
      to: 123
`), []string{"a"})
	if got := errText(t, err); !strings.Contains(got, "to for path hosts must be a non-empty string (borrow default)") {
		t.Errorf("error = %q", got)
	}
}

func TestPlanDuplicateKeysInCacheAreToleratedLastWins(t *testing.T) {
	res, err := borrow.Plan(borrow.Request{
		Base:     []byte(baseFixture),
		Cache:    []byte("dns:\n  nameserver: [https://first.invalid]\n  nameserver: [https://second.invalid]\n"),
		Spec:     []byte("borrow:\n  default:\n    dns.nameserver: replace\n"),
		Provider: "a",
		Known:    []string{"a"},
	})
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	want := map[string]any{"dns": map[string]any{"nameserver": []any{"https://second.invalid"}}}
	if got := overlayMap(t, res.Overlay); !reflect.DeepEqual(got, want) {
		t.Errorf("overlay = %#v\nwant %#v", got, want)
	}
}

func TestPlanRelocationWithPathPresentInBaseButAbsentFromCacheDoesNotWarn(t *testing.T) {
	res, err := borrow.Plan(borrow.Request{
		Base:  []byte(baseFixture),
		Cache: []byte("{}\n"),
		Spec: []byte(`
borrow:
  default:
    dns.nameserver:
      mode: replace
      to: dns.proxy-server-nameserver
`),
		Provider: "a",
		Known:    []string{"a"},
	})
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	if len(res.Warnings) != 0 {
		t.Errorf("warnings = %v, want none", res.Warnings)
	}
	if string(res.Overlay) != "{}\n" {
		t.Errorf("overlay = %q", res.Overlay)
	}
}
