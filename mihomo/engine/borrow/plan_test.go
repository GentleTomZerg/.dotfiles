package borrow_test

import (
	"reflect"
	"strings"
	"testing"

	"mio/borrow"
)

const baseFixture = `
proxy-providers: {}
mixed-port: 7890
dns:
  enable: true
  use-hosts: false
  nameserver:
    - https://doh.pub/dns-query
    - https://dns.alidns.com/dns-query
  fake-ip-filter:
    - "+.lan"
    - "+.ts.net"
    - "*.lan"
hosts:
  "base.example": 10.0.0.1
`

const providerA = `
dns:
  enable: true
  nameserver:
    - https://airport-a.invalid/api-query
    - https://doh.pub/dns-query
  fake-ip-filter:
    - "*.lan"
    - "*.linksys.com"
  use-hosts: true
hosts:
  "router-a.example": 192.168.1.1
`

const providerB = `
dns:
  nameserver:
    - https://airport-b.invalid/api-query
hosts:
  "router-b.example": 192.168.2.1
`

func plan(t *testing.T, spec, provider string, known ...string) borrow.Result {
	t.Helper()
	cache := providerA
	if provider == "b" {
		cache = providerB
	}
	res, err := borrow.Plan(borrow.Request{
		Base:     []byte(baseFixture),
		Cache:    []byte(cache),
		Spec:     []byte(spec),
		Provider: provider,
		Known:    known,
	})
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	return res
}

func TestPlanReplaceTakesCacheListAndDropsBase(t *testing.T) {
	res := plan(t, `
borrow:
  default:
    dns.nameserver: replace
`, "a", "a")
	want := map[string]any{"dns": map[string]any{"nameserver": []any{
		"https://airport-a.invalid/api-query",
		"https://doh.pub/dns-query",
	}}}
	if got := overlayMap(t, res.Overlay); !reflect.DeepEqual(got, want) {
		t.Errorf("overlay = %#v\nwant %#v", got, want)
	}
}

func TestPlanUnionMapsShallowMergeSubscriptionWins(t *testing.T) {
	res := plan(t, `
borrow:
  default:
    hosts: union
`, "a", "a")
	want := map[string]any{"hosts": map[string]any{
		"base.example":     "10.0.0.1",
		"router-a.example": "192.168.1.1",
	}}
	if got := overlayMap(t, res.Overlay); !reflect.DeepEqual(got, want) {
		t.Errorf("overlay = %#v\nwant %#v", got, want)
	}
}

func TestPlanReplaceScalar(t *testing.T) {
	res := plan(t, `
borrow:
  default:
    dns.use-hosts: replace
`, "a", "a")
	want := map[string]any{"dns": map[string]any{"use-hosts": true}}
	if got := overlayMap(t, res.Overlay); !reflect.DeepEqual(got, want) {
		t.Errorf("overlay = %#v\nwant %#v", got, want)
	}
}

func TestPlanMissingCachePathIsNoOp(t *testing.T) {
	res := plan(t, `
borrow:
  default:
    dns.fake-ip-filter: union
    dns.nameserver: union
`, "b", "b")
	got := overlayMap(t, res.Overlay)
	if _, exists := got["dns"].(map[string]any)["fake-ip-filter"]; exists {
		t.Errorf("overlay = %#v", got)
	}
}

func TestPlanEmptyCacheListIsNoOp(t *testing.T) {
	res, err := borrow.Plan(borrow.Request{
		Base:     []byte(baseFixture),
		Cache:    []byte("dns:\n  nameserver: []\n"),
		Spec:     []byte("borrow:\n  default:\n    dns.nameserver: replace\n"),
		Provider: "a",
		Known:    []string{"a"},
	})
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	got := overlayMap(t, res.Overlay)
	if len(got) != 0 {
		t.Errorf("overlay = %#v, want {}", got)
	}
}

func TestPlanEmptyBorrowBlockProducesEmptyOverlay(t *testing.T) {
	res := plan(t, `
borrow:
  default: {}
`, "a", "a")
	if res.Level != borrow.LevelDefault {
		t.Errorf("level = %q", res.Level)
	}
	if string(res.Overlay) != "{}\n" {
		t.Errorf("overlay = %q", res.Overlay)
	}
}

func TestPlanOverlayHoldsBorrowedPathsOnly(t *testing.T) {
	res := plan(t, `
borrow:
  default:
    dns.nameserver: union
    hosts: union
`, "a", "a")
	got := overlayMap(t, res.Overlay)
	if len(got) != 2 || got["dns"] == nil || got["hosts"] == nil {
		t.Errorf("overlay = %#v", got)
	}
}

func TestPlanProviderBlockIsCompleteRuleReplacingDefaultWholesale(t *testing.T) {
	res := plan(t, `
borrow:
  default:
    dns.nameserver: union
    dns.fake-ip-filter: union
    hosts: union
  a:
    dns.nameserver: replace
`, "a", "a", "b", "c")
	if res.Level != borrow.LevelProvider {
		t.Errorf("level = %q, want provider", res.Level)
	}
	got := overlayMap(t, res.Overlay)
	if _, ok := got["hosts"]; ok {
		t.Errorf("default's hosts leaked into provider rule: %#v", got)
	}
	if _, ok := got["dns"].(map[string]any)["fake-ip-filter"]; ok {
		t.Errorf("default's fake-ip-filter leaked into provider rule: %#v", got)
	}
	dns := got["dns"].(map[string]any)
	if !reflect.DeepEqual(dns["nameserver"], []any{
		"https://airport-a.invalid/api-query",
		"https://doh.pub/dns-query",
	}) {
		t.Errorf("nameserver = %#v", dns["nameserver"])
	}
}

func TestPlanProviderWithoutBlockFallsBackToDefault(t *testing.T) {
	res := plan(t, `
borrow:
  default:
    dns.nameserver: union
    hosts: union
  a:
    dns.nameserver: replace
`, "c", "a", "b", "c")
	if res.Level != borrow.LevelDefault {
		t.Errorf("level = %q, want default", res.Level)
	}
	got := overlayMap(t, res.Overlay)
	wantNS := []any{
		"https://airport-a.invalid/api-query",
		"https://doh.pub/dns-query",
		"https://dns.alidns.com/dns-query",
	}
	if ns := got["dns"].(map[string]any)["nameserver"]; !reflect.DeepEqual(ns, wantNS) {
		t.Errorf("nameserver = %#v\nwant %#v", ns, wantNS)
	}
	wantHosts := map[string]any{
		"base.example":     "10.0.0.1",
		"router-a.example": "192.168.1.1",
	}
	if hosts := got["hosts"]; !reflect.DeepEqual(hosts, wantHosts) {
		t.Errorf("hosts = %#v\nwant %#v", hosts, wantHosts)
	}
}

func TestPlanEmptyProviderBlockBorrowsNothing(t *testing.T) {
	res := plan(t, `
borrow:
  default:
    hosts: union
  a: {}
`, "a", "a", "b")
	if res.Level != borrow.LevelProvider {
		t.Errorf("level = %q", res.Level)
	}
	if string(res.Overlay) != "{}\n" {
		t.Errorf("overlay = %q", res.Overlay)
	}
}

func TestPlanRejectsProviderNotInKnownSet(t *testing.T) {
	_, err := borrow.Plan(borrow.Request{
		Base:     []byte(baseFixture),
		Cache:    []byte(providerA),
		Spec:     []byte("borrow:\n  default:\n    dns.nameserver: union\n"),
		Provider: "nope",
		Known:    []string{"a"},
	})
	got := errText(t, err)
	if !strings.Contains(got, "provider nope is not a known provider") {
		t.Errorf("error = %q", got)
	}
	if !strings.Contains(got, "known: a") {
		t.Errorf("error = %q", got)
	}
}

func TestPlanUnknownPathWarnsAndContinues(t *testing.T) {
	res := plan(t, `
borrow:
  default:
    dns.nameserverr: union
`, "a", "a")
	if len(res.Warnings) != 1 {
		t.Fatalf("warnings = %v, want 1", res.Warnings)
	}
	if !strings.Contains(res.Warnings[0], "unknown path dns.nameserverr (in neither base.yaml nor the provider cache)") {
		t.Errorf("warning = %q", res.Warnings[0])
	}
	if string(res.Overlay) != "{}\n" {
		t.Errorf("overlay = %q", res.Overlay)
	}
}

func TestPlanPathAbsentFromCacheButPresentInBaseIsSilent(t *testing.T) {
	res := plan(t, `
borrow:
  default:
    dns.fake-ip-filter: union
`, "b", "b")
	if len(res.Warnings) != 0 {
		t.Errorf("warnings = %v", res.Warnings)
	}
	if string(res.Overlay) != "{}\n" {
		t.Errorf("overlay = %q", res.Overlay)
	}
}
