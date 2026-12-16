package overlay

import "gopkg.in/yaml.v3"

// Apply combines base with one provider source according to rules. It never
// mutates base, source or the nodes reachable from them. On success it returns
// a fresh DocumentNode whose root is a mapping. On any error the returned
// document is nil and the report contains partial diagnostics in rule order.
func Apply(base, source *yaml.Node, rules []Rule) (*yaml.Node, Report, error) {
	baseRoot, baseDiags := canonicalDocument(base, "validate base")
	var (
		sourceRoot  *yaml.Node
		sourceDiags Diagnostics
	)
	if source != nil {
		sourceRoot, sourceDiags = canonicalDocument(source, "validate source")
	}
	allDiags := append(baseDiags, sourceDiags...)
	if len(allDiags) > 0 {
		return nil, Report{}, allDiags
	}

	report := Report{Changes: make([]Change, 0, len(rules))}
	var applyDiags Diagnostics
	for _, rule := range rules {
		change, diags := applyRule(baseRoot, sourceRoot, rule)
		report.Changes = append(report.Changes, change)
		applyDiags = append(applyDiags, diags...)
	}
	if len(applyDiags) > 0 {
		return nil, report, applyDiags
	}
	doc := &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{baseRoot}}
	return doc, report, nil
}

func applyRule(baseRoot, sourceRoot *yaml.Node, rule Rule) (Change, Diagnostics) {
	change := Change{
		Path:     rule.display,
		Mode:     rule.mode,
		Required: rule.required,
	}

	if rule.mode != Merge && rule.mode != Replace {
		return failRule(change, rule, rule.display, ReasonInvalidRule, "rule has an invalid mode")
	}

	sourceNode, status := lookupSource(sourceRoot, rule.segments)
	if status == lookupIncompatible {
		return unusableOrIncompatible(change, rule, ReasonIncompatibleSource, "source path crosses a non-mapping segment")
	}
	if status == lookupMissing {
		return unusableOrIncompatible(change, rule, ReasonMissing, "source path is missing")
	}
	if isNullNode(sourceNode) {
		return unusableOrIncompatible(change, rule, ReasonNull, "source value is null")
	}
	if isEmptyCollection(sourceNode) {
		return unusableOrIncompatible(change, rule, ReasonEmptyCollection, "source collection is empty")
	}
	if rule.mode == Merge && sourceNode.Kind == yaml.ScalarNode {
		return failRule(change, rule, rule.display, ReasonScalarMerge, "cannot merge a scalar source value")
	}

	parentSegments := rule.segments[:len(rule.segments)-1]
	destSegment := rule.segments[len(rule.segments)-1]
	current := baseRoot
	parentMissing := false
	for i, segment := range parentSegments {
		idx := findStringKey(current, segment)
		if idx < 0 {
			parentMissing = true
			break
		}
		child := current.Content[idx+1]
		if child.Kind != yaml.MappingNode {
			path := formatSegments(rule.segments[:i+1])
			return failRule(change, rule, path, ReasonNonMappingParent, "destination parent is not a mapping")
		}
		current = child
	}

	if parentMissing {
		// Validated source and operation: create only the needed parent mappings.
		current = baseRoot
		for _, segment := range parentSegments {
			idx := findStringKey(current, segment)
			if idx < 0 {
				child := newMappingNode()
				current.Content = append(current.Content, newStringKey(segment), child)
				change.Counts.Added++
				current = child
				continue
			}
			current = current.Content[idx+1]
		}
		current.Content = append(current.Content, newStringKey(destSegment), cloneCanonical(sourceNode))
		change.Counts.Added++
		return applied(change)
	}

	destIdx := findStringKey(current, destSegment)
	if destIdx < 0 {
		current.Content = append(current.Content, newStringKey(destSegment), cloneCanonical(sourceNode))
		change.Counts.Added++
		return applied(change)
	}

	destNode := current.Content[destIdx+1]
	if rule.mode == Replace {
		current.Content[destIdx+1] = cloneCanonical(sourceNode)
		change.Counts.Replaced++
		return applied(change)
	}

	if destNode.Kind != sourceNode.Kind {
		return unusableOrIncompatible(change, rule, ReasonIncompatibleKind, "source kind is incompatible with the local destination")
	}
	current.Content[destIdx+1] = mergeNode(destNode, sourceNode, rule.segments, &change)
	if len(change.Conflicts) > 0 {
		if rule.required {
			return failRule(change, rule, rule.display, ReasonIncompatibleKind, "required merge retained incompatible nested kinds")
		}
		change.Outcome = OutcomeWarning
		change.Reason = ReasonIncompatibleKind
		return change, nil
	}
	return applied(change)
}

// unusableOrIncompatible handles a value that cannot supply usable data:
// required rules fail, missing/null optional rules skip, and other optional
// incompatibilities warn while preserving local data.
func unusableOrIncompatible(change Change, rule Rule, reason Reason, message string) (Change, Diagnostics) {
	if rule.required {
		return failRule(change, rule, rule.display, reason, message)
	}
	change.Reason = reason
	if reason == ReasonMissing || reason == ReasonNull {
		change.Outcome = OutcomeSkipped
	} else {
		change.Outcome = OutcomeWarning
	}
	return change, nil
}

func failRule(change Change, rule Rule, path string, reason Reason, message string) (Change, Diagnostics) {
	change.Outcome = OutcomeFailed
	change.Reason = reason
	return change, Diagnostics{ruleDiag(rule, path, reason, message)}
}

func applied(change Change) (Change, Diagnostics) {
	change.Outcome = OutcomeApplied
	change.Reason = ReasonApplied
	return change, nil
}

func ruleDiag(rule Rule, path string, reason Reason, message string) Diagnostic {
	return Diagnostic{
		Path:      path,
		Operation: "Apply",
		Reason:    reason,
		Position:  rule.pos,
		Message:   message,
	}
}

func mergeMapping(dest, src *yaml.Node, prefix []string, change *Change) {
	for i := 0; i < len(src.Content); i += 2 {
		srcKey := src.Content[i]
		srcVal := src.Content[i+1]
		nestedPath := appendPath(prefix, keySegment(srcKey))

		idx := findKeyIndex(dest, srcKey)
		if idx < 0 {
			dest.Content = append(dest.Content, cloneCanonical(srcKey), cloneCanonical(srcVal))
			change.Counts.Added++
			continue
		}
		destVal := dest.Content[idx+1]
		if nodeEqual(destVal, srcVal) {
			continue
		}
		dest.Content[idx+1] = mergeNode(destVal, srcVal, nestedPath, change)
	}
}

// mergeNode combines one source value with an existing local value. Nested
// values retain the local branch on incompatible kinds and record a conflict.
func mergeNode(dest, src *yaml.Node, path []string, change *Change) *yaml.Node {
	if dest.Kind == src.Kind {
		switch dest.Kind {
		case yaml.MappingNode:
			mergeMapping(dest, src, path, change)
			return dest
		case yaml.SequenceNode:
			return mergeList(dest, src, change)
		case yaml.ScalarNode:
			change.Counts.KeptLocal++
			return dest
		}
	}
	change.Conflicts = append(change.Conflicts, Conflict{
		Path:   formatSegments(path),
		Reason: ReasonIncompatibleKind,
	})
	change.Counts.Conflicts++
	return dest
}

func mergeList(dest, src *yaml.Node, change *Change) *yaml.Node {
	out := &yaml.Node{Kind: yaml.SequenceNode, Tag: src.Tag}
	if out.Tag == "" {
		out.Tag = "!!seq"
	}
	kept := make([]*yaml.Node, 0, len(src.Content)+len(dest.Content))

	add := func(item *yaml.Node, fromSource bool) {
		for _, prior := range kept {
			if nodeEqual(prior, item) {
				change.Counts.Duplicates++
				return
			}
		}
		cloned := cloneCanonical(item)
		kept = append(kept, cloned)
		out.Content = append(out.Content, cloned)
		if fromSource {
			change.Counts.Added++
		}
	}
	for _, item := range src.Content {
		add(item, true)
	}
	for _, item := range dest.Content {
		add(item, false)
	}
	return out
}
