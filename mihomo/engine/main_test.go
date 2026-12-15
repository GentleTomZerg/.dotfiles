package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return path
}

const testBase = `
dns:
  nameserver:
    - https://doh.pub/dns-query
`

const testCache = `
dns:
  nameserver:
    - https://airport.invalid/api-query
`

const testSpec = `
borrow:
  default:
    dns.nameserver: union
`

func TestRunValidateValidSpecIsSilentSuccess(t *testing.T) {
	dir := t.TempDir()
	spec := writeFile(t, dir, "borrow.yaml", testSpec)
	var stdout, stderr bytes.Buffer
	code := run([]string{"borrow", "validate", spec, "a\nb\n"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, stderr.String())
	}
	if stdout.Len() != 0 || stderr.Len() != 0 {
		t.Errorf("stdout = %q stderr = %q, want both empty", stdout.String(), stderr.String())
	}
}

func TestRunValidateInvalidSpecReportsErrorLine(t *testing.T) {
	dir := t.TempDir()
	spec := writeFile(t, dir, "borrow.yaml", "borrow:\n  default:\n    hosts: unoin\n")
	var stdout, stderr bytes.Buffer
	code := run([]string{"borrow", "validate", spec, "a"}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout = %q, want empty", stdout.String())
	}
	if !strings.Contains(stderr.String(), "unknown mode unoin for path hosts (borrow default)") {
		t.Errorf("stderr = %q", stderr.String())
	}
}

func TestRunPlanWritesOverlayAndPrintsLevel(t *testing.T) {
	dir := t.TempDir()
	base := writeFile(t, dir, "base.yaml", testBase)
	cache := writeFile(t, dir, "cache.yaml", testCache)
	spec := writeFile(t, dir, "borrow.yaml", testSpec)
	out := filepath.Join(dir, "overlay.yaml")
	var stdout, stderr bytes.Buffer
	code := run([]string{"borrow", "plan", base, cache, spec, "a", "a", out}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, stderr.String())
	}
	if stdout.String() != "default\n" {
		t.Errorf("stdout = %q, want default level", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", stderr.String())
	}
	body, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read overlay: %v", err)
	}
	if !strings.Contains(string(body), "https://airport.invalid/api-query") ||
		!strings.Contains(string(body), "https://doh.pub/dns-query") {
		t.Errorf("overlay = %s", body)
	}
}

func TestRunPlanProviderBlockPrintsProviderLevel(t *testing.T) {
	dir := t.TempDir()
	spec := writeFile(t, dir, "borrow.yaml", `
borrow:
  default:
    dns.nameserver: replace
  a:
    dns.nameserver: union
`)
	base := writeFile(t, dir, "base.yaml", testBase)
	cache := writeFile(t, dir, "cache.yaml", testCache)
	out := filepath.Join(dir, "overlay.yaml")
	var stdout, stderr bytes.Buffer
	code := run([]string{"borrow", "plan", base, cache, spec, "a", "a", out}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, stderr.String())
	}
	if stdout.String() != "provider\n" {
		t.Errorf("stdout = %q, want provider level", stdout.String())
	}
}

func TestRunPlanWarningsGoToStderr(t *testing.T) {
	dir := t.TempDir()
	spec := writeFile(t, dir, "borrow.yaml", "borrow:\n  default:\n    dns.nameserverr: union\n")
	base := writeFile(t, dir, "base.yaml", testBase)
	cache := writeFile(t, dir, "cache.yaml", testCache)
	out := filepath.Join(dir, "overlay.yaml")
	var stdout, stderr bytes.Buffer
	code := run([]string{"borrow", "plan", base, cache, spec, "a", "a", out}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "unknown path dns.nameserverr") {
		t.Errorf("stderr = %q", stderr.String())
	}
	if stdout.String() != "default\n" {
		t.Errorf("stdout = %q", stdout.String())
	}
}

func TestRunPlanInvalidProviderLeavesNoOverlay(t *testing.T) {
	dir := t.TempDir()
	base := writeFile(t, dir, "base.yaml", testBase)
	cache := writeFile(t, dir, "cache.yaml", testCache)
	spec := writeFile(t, dir, "borrow.yaml", testSpec)
	out := filepath.Join(dir, "overlay.yaml")
	var stdout, stderr bytes.Buffer
	code := run([]string{"borrow", "plan", base, cache, spec, "nope", "a", out}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout = %q, want empty", stdout.String())
	}
	if !strings.Contains(stderr.String(), "provider nope is not a known provider") {
		t.Errorf("stderr = %q", stderr.String())
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Errorf("overlay file should not exist after failure (stat err = %v)", err)
	}
}

func TestRunPlanWrongArgCountPrintsUsageAndFails(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"borrow", "plan", "only-one"}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout = %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), "usage") {
		t.Errorf("stderr = %q", stderr.String())
	}
}

func TestRunUnknownActionFails(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"borrow", "frobnicate"}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "unknown action frobnicate") {
		t.Errorf("stderr = %q", stderr.String())
	}
}

func TestRunMissingSpecFileReportsReadError(t *testing.T) {
	dir := t.TempDir()
	var stdout, stderr bytes.Buffer
	code := run([]string{"borrow", "validate", filepath.Join(dir, "nope.yaml"), "a"}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "borrow:") || !strings.Contains(stderr.String(), "nope.yaml") {
		t.Errorf("stderr = %q", stderr.String())
	}
}

func TestRunKnownNamesSplitsLinesAndDropsEmpty(t *testing.T) {
	dir := t.TempDir()
	spec := writeFile(t, dir, "borrow.yaml", "borrow:\n  default:\n    hosts: union\n  typo:\n    hosts: union\n")
	var stdout, stderr bytes.Buffer
	code := run([]string{"borrow", "validate", spec, "a\nb\n"}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "known: a, b)") {
		t.Errorf("stderr = %q", stderr.String())
	}
}
