package borrow_test

import (
	"strings"
	"testing"

	"mio/borrow"
)

func errText(t *testing.T, err error) string {
	t.Helper()
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	return err.Error()
}

func TestValidateValidSpecPassesSilently(t *testing.T) {
	if err := borrow.Validate([]byte(`
borrow:
  default:
    dns.nameserver: union
`), []string{"a", "b", "c"}); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}

func TestValidateCompleteProviderBlockPasses(t *testing.T) {
	if err := borrow.Validate([]byte(`
borrow:
  default:
    dns.nameserver: union
    dns.fake-ip-filter: union
    hosts: union
  a:
    dns.nameserver: replace
  b: {}
`), []string{"a", "b", "c"}); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}

func TestValidateUnknownModeNamesModePathAndBlock(t *testing.T) {
	err := borrow.Validate([]byte(`
borrow:
  default:
    dns.nameserver: unoin
`), []string{"a"})
	got := errText(t, err)
	if !strings.Contains(got, "borrow: unknown mode unoin for path dns.nameserver (borrow default)") {
		t.Errorf("error = %q", got)
	}
}

func TestValidateMissingModeIsRejected(t *testing.T) {
	err := borrow.Validate([]byte(`
borrow:
  default:
    dns.nameserver:
`), []string{"a"})
	if got := errText(t, err); !strings.Contains(got, "unknown mode") {
		t.Errorf("error = %q", got)
	}
}

func TestValidateEmptyPathIsRejected(t *testing.T) {
	err := borrow.Validate([]byte(`
borrow:
  default:
    "": union
`), []string{"a"})
	if got := errText(t, err); !strings.Contains(got, "an entry has no path (borrow default)") {
		t.Errorf("error = %q", got)
	}
}

func TestValidateNonMapBlockIsRejected(t *testing.T) {
	err := borrow.Validate([]byte(`
borrow:
  default:
    - hosts
`), []string{"a"})
	if got := errText(t, err); !strings.Contains(got, "borrow block for default is not a map of path: mode") {
		t.Errorf("error = %q", got)
	}
}

func TestValidateMalformedInactiveProviderBlockStillFails(t *testing.T) {
	err := borrow.Validate([]byte(`
borrow:
  default:
    dns.nameserver: union
  b:
    hosts: unoin
`), []string{"a", "b"})
	if got := errText(t, err); !strings.Contains(got, "unknown mode unoin for path hosts (borrow b)") {
		t.Errorf("error = %q", got)
	}
}

func TestValidateDuplicatePathInOneBlockIsRejected(t *testing.T) {
	err := borrow.Validate([]byte(`
borrow:
  default:
    hosts: union
    hosts: replace
`), []string{"a"})
	if got := errText(t, err); !strings.Contains(got, "duplicate path hosts (borrow default)") {
		t.Errorf("error = %q", got)
	}
}

func TestValidateEmptyProviderBlockIsLegalAndSilent(t *testing.T) {
	if err := borrow.Validate([]byte(`
borrow:
  default:
    hosts: union
  a: {}
`), []string{"a"}); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}

func TestValidateOrphanBlockNamesKnownProviders(t *testing.T) {
	err := borrow.Validate([]byte(`
borrow:
  default:
    hosts: union
  typo-name:
    hosts: union
`), []string{"a", "b", "c"})
	got := errText(t, err)
	if !strings.Contains(got, "block typo-name names no known provider") {
		t.Errorf("error = %q", got)
	}
	if !strings.Contains(got, "known: a, b, c") {
		t.Errorf("error = %q", got)
	}
}

func TestValidateKnownProviderWithNoBlockAndNoDefaultFails(t *testing.T) {
	err := borrow.Validate([]byte(`
borrow:
  a:
    hosts: union
`), []string{"a", "b", "c"})
	got := errText(t, err)
	if !strings.Contains(got, "no borrow block for provider b and no default") {
		t.Errorf("error = %q", got)
	}
	if !strings.Contains(got, "no borrow block for provider c and no default") {
		t.Errorf("error = %q", got)
	}
}

func TestValidateProviderWithNoBlockResolvesThroughDefault(t *testing.T) {
	if err := borrow.Validate([]byte(`
borrow:
  default:
    hosts: union
`), []string{"a", "b"}); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}

func TestValidateBorrowKeyMissingWithKnownProvidersFails(t *testing.T) {
	err := borrow.Validate([]byte("other: {}\n"), []string{"a"})
	if got := errText(t, err); !strings.Contains(got, "no borrow block for provider a and no default") {
		t.Errorf("error = %q", got)
	}
}
