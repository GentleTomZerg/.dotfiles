// Package borrow evaluates a borrow spec against the machine base and one
// provider cache, producing the runtime overlay.
//
// The package is pure: it reads no files, environment variables, or process
// state. Its two entry points are Validate and Plan.
package borrow

import (
	"strings"
)

// Request carries the documents Plan evaluates and the provider to borrow for.
type Request struct {
	Base     []byte
	Cache    []byte
	Spec     []byte
	Provider string
	Known    []string
}

// Result is the outcome of a successful Plan.
type Result struct {
	// Overlay is a YAML mapping document; "{}" when nothing was borrowed.
	Overlay []byte
	// Level says which borrow block applied: the provider's own or default.
	Level Level
	// Warnings are unknown-path diagnostics; the build proceeds.
	Warnings []string
}

// Level identifies the borrow block that supplied a provider's rule.
type Level string

const (
	LevelDefault  Level = "default"
	LevelProvider Level = "provider"
)

// diagnostics is a multi-line error: one human-readable line per problem.
type diagnostics struct {
	msgs []string
}

func (d *diagnostics) Error() string {
	return strings.Join(d.msgs, "\n")
}

// Validate checks a whole spec against the known provider names.
func Validate(spec []byte, known []string) error {
	s, parseErrs, err := parseSpec(spec)
	if err != nil {
		return err
	}
	msgs := append(parseErrs, s.crossRefErrors(known, "", false)...)
	if len(msgs) > 0 {
		return &diagnostics{msgs: msgs}
	}
	return nil
}

// Plan validates the spec, resolves the provider's rule, and builds the overlay.
func Plan(req Request) (Result, error) {
	s, parseErrs, err := parseSpec(req.Spec)
	if err != nil {
		return Result{}, err
	}
	msgs := append(parseErrs, s.crossRefErrors(req.Known, req.Provider, true)...)
	if len(msgs) > 0 {
		return Result{}, &diagnostics{msgs: msgs}
	}
	base, err := decodeDoc("base", req.Base)
	if err != nil {
		return Result{}, err
	}
	cache, err := decodeDoc("cache", req.Cache)
	if err != nil {
		return Result{}, err
	}
	blk, level := s.resolveBlock(req.Provider)
	overlay := map[string]any{}
	var warnings []string
	for _, e := range blk.entries {
		src := dottedPath(e.path)
		dest := dottedPath(e.to)
		cacheVal := lookup(cache, src)
		baseVal := lookup(base, dest)
		if cacheVal == nil && lookup(base, src) == nil && baseVal == nil {
			warnings = append(warnings, "borrow: unknown path "+e.path+
				" (in neither base.yaml nor the provider cache)")
			continue
		}
		if cacheVal == nil || isEmptyCollection(cacheVal) {
			continue
		}
		setPath(overlay, dest, combineValue(e.mode, cacheVal, baseVal))
	}
	out, err := renderOverlay(overlay)
	if err != nil {
		return Result{}, err
	}
	return Result{Overlay: out, Level: level, Warnings: warnings}, nil
}
