// Package overlay parses mio import policies and applies them to immutable
// YAML documents. It performs no I/O, clock, environment or path discovery.
//
// ParsePolicy turns an x-mio.import mapping into validated, opaque Rules.
// Apply combines a base document with one provider source document according
// to those rules, returning a fresh document and a value-free Report. On any
// error Apply returns a nil document and retains partial diagnostics in the
// report.
package overlay

import (
	"fmt"
	"strings"
)

// Mode says how an imported value combines with the local base value.
type Mode string

const (
	Merge   Mode = "merge"
	Replace Mode = "replace"
)

// Outcome is the result of evaluating one rule.
type Outcome string

const (
	OutcomeApplied Outcome = "applied"
	OutcomeSkipped Outcome = "skipped"
	OutcomeWarning Outcome = "warning"
	OutcomeFailed  Outcome = "failed"
)

// Reason is a stable identifier for why a rule produced its outcome.
type Reason string

const (
	// Policy parsing reasons.
	ReasonEmptyPath        Reason = "empty_path"
	ReasonEmptySegment     Reason = "empty_segment"
	ReasonInvalidEscape    Reason = "invalid_escape"
	ReasonDanglingEscape   Reason = "dangling_escape"
	ReasonDuplicatePath    Reason = "duplicate_path"
	ReasonPathOverlap      Reason = "path_overlap"
	ReasonInvalidMode      Reason = "invalid_mode"
	ReasonInvalidRule      Reason = "invalid_rule"
	ReasonUnknownField     Reason = "unknown_field"
	ReasonInvalidRequired  Reason = "invalid_required"
	ReasonDuplicateField   Reason = "duplicate_field"
	ReasonInvalidKey       Reason = "invalid_key"
	ReasonInvalidPolicy    Reason = "invalid_policy"
	ReasonInvalidDocument  Reason = "invalid_document"
	ReasonDuplicateKey     Reason = "duplicate_key"
	ReasonAliasCycle       Reason = "alias_cycle"
	ReasonUnsupportedMerge Reason = "unsupported_merge_key"

	// Applying reasons.
	ReasonApplied            Reason = "applied"
	ReasonMissing            Reason = "missing"
	ReasonNull               Reason = "null"
	ReasonEmptyCollection    Reason = "empty_collection"
	ReasonIncompatibleSource Reason = "incompatible_source"
	ReasonIncompatibleKind   Reason = "incompatible_kind"
	ReasonScalarMerge        Reason = "scalar_merge"
	ReasonNonMappingParent   Reason = "non_mapping_parent"
)

// Position is a YAML source location. Zero means unavailable.
type Position struct {
	Line   int
	Column int
}

// Rule is a validated import rule. Rules can only be constructed by
// ParsePolicy, which guarantees a valid path, mode and source position.
type Rule struct {
	segments []string
	display  string
	mode     Mode
	required bool
	pos      Position
}

// Path returns the decoded path segments. The returned slice is a copy.
func (r Rule) Path() []string {
	return append([]string(nil), r.segments...)
}

// Display returns the canonical escaped dotted path.
func (r Rule) Display() string { return r.display }

// Mode returns the rule's merge or replace mode.
func (r Rule) Mode() Mode { return r.mode }

// Required reports whether unusable or conflicting source data fails the rule.
func (r Rule) Required() bool { return r.required }

// Position returns the YAML location of the policy entry.
func (r Rule) Position() Position { return r.pos }

// Conflict identifies a nested path retained locally during a merge.
type Conflict struct {
	Path   string
	Reason Reason
}

// Counts is a value-free summary of work done by one rule.
type Counts struct {
	Added      int // mapping entries or list elements newly added
	Replaced   int // existing destination entries replaced wholesale
	Duplicates int // list entries discarded during merge
	KeptLocal  int // local scalar values retained over source values
	Conflicts  int // incompatible nested kinds retained locally
}

// Change is the stable outcome of evaluating one rule.
type Change struct {
	Path      string
	Mode      Mode
	Required  bool
	Outcome   Outcome
	Reason    Reason
	Conflicts []Conflict
	Counts    Counts
}

// Report contains one Change per evaluated rule, in rule order.
type Report struct {
	Changes []Change
}

// Diagnostic describes one value-free policy or document problem.
type Diagnostic struct {
	Path      string
	Operation string
	Reason    Reason
	Position  Position
	Message   string
}

// Diagnostics is an accumulated error. It never includes configuration values.
type Diagnostics []Diagnostic

func (d Diagnostics) Error() string {
	parts := make([]string, 0, len(d))
	for _, diag := range d {
		var b strings.Builder
		b.WriteString("overlay")
		if diag.Position.Line > 0 {
			fmt.Fprintf(&b, ": line %d column %d", diag.Position.Line, diag.Position.Column)
		}
		if diag.Path != "" {
			b.WriteString(": ")
			b.WriteString(diag.Path)
		}
		b.WriteString(": ")
		b.WriteString(string(diag.Reason))
		if diag.Message != "" {
			b.WriteString(": ")
			b.WriteString(diag.Message)
		}
		parts = append(parts, b.String())
	}
	return strings.Join(parts, "\n")
}
