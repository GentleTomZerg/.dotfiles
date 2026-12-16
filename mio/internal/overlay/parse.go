package overlay

import (
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// ParsePolicy validates an x-mio.import mapping and returns opaque rules.
// A nil policy or an empty mapping yields no rules. On error it returns all
// accumulated diagnostics and no rules.
func ParsePolicy(policy *yaml.Node) ([]Rule, error) {
	if policy == nil {
		return nil, nil
	}
	if policy.Kind == yaml.DocumentNode {
		if len(policy.Content) == 0 {
			return nil, Diagnostics{{Reason: ReasonInvalidPolicy, Message: "policy document is empty", Operation: "ParsePolicy"}}
		}
		policy = policy.Content[0]
	}
	if policy.Kind != yaml.MappingNode {
		return nil, Diagnostics{{
			Reason:    ReasonInvalidPolicy,
			Position:  positionOf(policy),
			Message:   "policy is not a mapping",
			Operation: "ParsePolicy",
		}}
	}
	if len(policy.Content)%2 != 0 {
		return nil, Diagnostics{{
			Reason:    ReasonInvalidPolicy,
			Position:  positionOf(policy),
			Message:   "malformed policy mapping",
			Operation: "ParsePolicy",
		}}
	}

	var (
		rules []Rule
		diags Diagnostics
	)
	var paths []pathEntry

	for i := 0; i < len(policy.Content); i += 2 {
		keyNode := policy.Content[i]
		valNode := policy.Content[i+1]

		if keyNode.Kind != yaml.ScalarNode || keyNode.Tag != "!!str" {
			diags = append(diags, Diagnostic{
				Path:      "<key>",
				Operation: "ParsePolicy",
				Reason:    ReasonInvalidKey,
				Position:  positionOf(keyNode),
				Message:   "import path key must be a string",
			})
			continue
		}

		segments, errDiag := parsePath(keyNode.Value, positionOf(keyNode))
		if errDiag != nil {
			diags = append(diags, *errDiag)
			continue
		}
		display := formatSegments(segments)
		paths = append(paths, pathEntry{segments: segments, display: display, pos: positionOf(keyNode)})

		mode, required, ruleDiags := parseRuleValue(valNode, display)
		diags = append(diags, ruleDiags...)
		if len(ruleDiags) > 0 {
			continue
		}
		rules = append(rules, Rule{
			segments: segments,
			display:  display,
			mode:     mode,
			required: required,
			pos:      positionOf(keyNode),
		})
	}

	diags = append(diags, checkPathCollisions(paths)...)
	if len(diags) > 0 {
		return nil, diags
	}
	return rules, nil
}

func parseRuleValue(node *yaml.Node, path string) (Mode, bool, Diagnostics) {
	var diags Diagnostics
	if node.Kind == yaml.ScalarNode {
		if node.Tag != "!!str" {
			return "", false, Diagnostics{modeDiag(path, node)}
		}
		mode, ok := parseMode(node.Value)
		if !ok {
			return "", false, Diagnostics{modeDiag(path, node)}
		}
		return mode, false, nil
	}
	if node.Kind != yaml.MappingNode || len(node.Content)%2 != 0 {
		return "", false, Diagnostics{{
			Path: path, Operation: "ParsePolicy", Reason: ReasonInvalidRule,
			Position: positionOf(node), Message: "rule must be a mode or {mode, required}",
		}}
	}

	var (
		modeSet  bool
		mode     Mode
		required bool
		seen     = map[string]bool{}
	)
	for i := 0; i < len(node.Content); i += 2 {
		key := node.Content[i]
		val := node.Content[i+1]
		field := key.Value
		if key.Kind != yaml.ScalarNode || key.Tag != "!!str" {
			diags = append(diags, Diagnostic{
				Path: path, Operation: "ParsePolicy", Reason: ReasonUnknownField,
				Position: positionOf(key), Message: "rule field name must be a string",
			})
			continue
		}
		if seen[field] {
			diags = append(diags, Diagnostic{
				Path: path, Operation: "ParsePolicy", Reason: ReasonDuplicateField,
				Position: positionOf(key), Message: "duplicate rule field " + field,
			})
			continue
		}
		seen[field] = true
		switch field {
		case "mode":
			if val.Kind != yaml.ScalarNode || val.Tag != "!!str" {
				diags = append(diags, modeDiag(path, val))
				continue
			}
			parsed, ok := parseMode(val.Value)
			if !ok {
				diags = append(diags, modeDiag(path, val))
				continue
			}
			mode = parsed
			modeSet = true
		case "required":
			if val.Kind != yaml.ScalarNode || val.Tag != "!!bool" {
				diags = append(diags, requiredDiag(path, val))
				continue
			}
			parsed, err := strconv.ParseBool(strings.ToLower(val.Value))
			if err != nil {
				diags = append(diags, requiredDiag(path, val))
				continue
			}
			required = parsed
		default:
			diags = append(diags, Diagnostic{
				Path: path, Operation: "ParsePolicy", Reason: ReasonUnknownField,
				Position: positionOf(key), Message: "unknown rule field " + field,
			})
		}
	}
	if !modeSet && len(diags) == 0 {
		diags = append(diags, Diagnostic{
			Path: path, Operation: "ParsePolicy", Reason: ReasonInvalidRule,
			Position: positionOf(node), Message: "rule mapping requires mode",
		})
	}
	return mode, required, diags
}

func parseMode(value string) (Mode, bool) {
	switch Mode(value) {
	case Merge:
		return Merge, true
	case Replace:
		return Replace, true
	default:
		return "", false
	}
}

func modeDiag(path string, node *yaml.Node) Diagnostic {
	return Diagnostic{
		Path: path, Operation: "ParsePolicy", Reason: ReasonInvalidMode,
		Position: positionOf(node), Message: "rule mode must be merge or replace",
	}
}

func requiredDiag(path string, node *yaml.Node) Diagnostic {
	return Diagnostic{
		Path: path, Operation: "ParsePolicy", Reason: ReasonInvalidRequired,
		Position: positionOf(node), Message: "required must be a boolean",
	}
}

// parsePath splits a dotted path at unescaped dots. Only \. and \\ escapes
// are recognised.
func parsePath(raw string, pos Position) ([]string, *Diagnostic) {
	if raw == "" {
		return nil, &Diagnostic{
			Operation: "ParsePolicy", Reason: ReasonEmptyPath,
			Position: pos, Message: "import path is empty",
		}
	}
	var (
		segments []string
		current  strings.Builder
		runes    = []rune(raw)
	)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		switch r {
		case '\\':
			if i+1 >= len(runes) {
				return nil, &Diagnostic{
					Operation: "ParsePolicy", Reason: ReasonDanglingEscape,
					Position: pos, Message: "dangling escape at end of path",
				}
			}
			next := runes[i+1]
			if next != '.' && next != '\\' {
				return nil, &Diagnostic{
					Operation: "ParsePolicy", Reason: ReasonInvalidEscape,
					Position: pos, Message: "only \\. and \\\\ escapes are allowed",
				}
			}
			current.WriteRune(next)
			i++
		case '.':
			if current.Len() == 0 {
				return nil, &Diagnostic{
					Operation: "ParsePolicy", Reason: ReasonEmptySegment,
					Position: pos, Message: "path contains an empty segment",
				}
			}
			segments = append(segments, current.String())
			current.Reset()
		default:
			current.WriteRune(r)
		}
	}
	if current.Len() == 0 {
		return nil, &Diagnostic{
			Operation: "ParsePolicy", Reason: ReasonEmptySegment,
			Position: pos, Message: "path contains an empty segment",
		}
	}
	segments = append(segments, current.String())
	return segments, nil
}

func formatSegments(segments []string) string {
	out := make([]string, len(segments))
	for i, segment := range segments {
		var b strings.Builder
		for _, r := range segment {
			switch r {
			case '\\':
				b.WriteString(`\\`)
			case '.':
				b.WriteString(`\.`)
			default:
				b.WriteRune(r)
			}
		}
		out[i] = b.String()
	}
	return strings.Join(out, ".")
}

type pathEntry struct {
	segments []string
	display  string
	pos      Position
}

func checkPathCollisions(paths []pathEntry) Diagnostics {
	var diags Diagnostics
	for i := 0; i < len(paths); i++ {
		for j := 0; j < i; j++ {
			a := paths[j]
			b := paths[i]
			if slices.Equal(a.segments, b.segments) {
				diags = append(diags, Diagnostic{
					Path: b.display, Operation: "ParsePolicy", Reason: ReasonDuplicatePath,
					Position: b.pos, Message: "duplicate decoded import path",
				})
				break
			}
			if isPrefix(a.segments, b.segments) || isPrefix(b.segments, a.segments) {
				diags = append(diags, Diagnostic{
					Path: b.display, Operation: "ParsePolicy", Reason: ReasonPathOverlap,
					Position: b.pos, Message: "import path overlaps ancestor or descendant",
				})
				break
			}
		}
	}
	return diags
}

func isPrefix(prefix, path []string) bool {
	if len(prefix) >= len(path) {
		return false
	}
	return slices.Equal(prefix, path[:len(prefix)])
}

func positionOf(n *yaml.Node) Position {
	if n == nil {
		return Position{}
	}
	return Position{Line: n.Line, Column: n.Column}
}
