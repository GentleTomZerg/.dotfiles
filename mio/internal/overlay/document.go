package overlay

import (
	"reflect"
	"slices"

	"gopkg.in/yaml.v3"
)

// canonicalDocument validates and deep-copies one YAML document root. Aliases
// are expanded, anchors and comments dropped, and duplicate mapping keys or
// cycles rejected. The returned root is always a mapping node.
func canonicalDocument(root *yaml.Node, operation string) (*yaml.Node, Diagnostics) {
	if root == nil {
		return nil, Diagnostics{{
			Operation: operation,
			Reason:    ReasonInvalidDocument,
			Message:   "document is missing",
		}}
	}
	if root.Kind == yaml.DocumentNode {
		if len(root.Content) != 1 {
			return nil, Diagnostics{{
				Operation: operation,
				Reason:    ReasonInvalidDocument,
				Position:  positionOf(root),
				Message:   "document must contain exactly one root node",
			}}
		}
		root = root.Content[0]
	}
	if root.Kind != yaml.MappingNode {
		return nil, Diagnostics{{
			Operation: operation,
			Reason:    ReasonInvalidDocument,
			Position:  positionOf(root),
			Message:   "document root must be a mapping",
		}}
	}

	var diags Diagnostics
	active := map[*yaml.Node]bool{}
	out := cloneValue(root, nil, active, operation, &diags)
	if len(diags) > 0 {
		return nil, diags
	}
	return out, nil
}

func cloneValue(n *yaml.Node, path []string, active map[*yaml.Node]bool, operation string, diags *Diagnostics) *yaml.Node {
	if n == nil {
		appendDiag(diags, Diagnostic{
			Path: formatSegments(path), Operation: operation, Reason: ReasonInvalidDocument,
			Message: "missing node",
		})
		return nil
	}
	if active[n] {
		appendDiag(diags, Diagnostic{
			Path: formatSegments(path), Operation: operation, Reason: ReasonAliasCycle,
			Position: positionOf(n), Message: "alias cycle",
		})
		return nil
	}

	switch n.Kind {
	case yaml.AliasNode:
		if n.Alias == nil {
			appendDiag(diags, Diagnostic{
				Path: formatSegments(path), Operation: operation, Reason: ReasonInvalidDocument,
				Position: positionOf(n), Message: "alias has no target",
			})
			return nil
		}
		active[n] = true
		defer delete(active, n)
		return cloneValue(n.Alias, path, active, operation, diags)
	case yaml.ScalarNode:
		out := &yaml.Node{
			Kind:  yaml.ScalarNode,
			Tag:   n.Tag,
			Value: n.Value,
			Style: n.Style,
		}
		if out.Tag == "" {
			out.Tag = "!!str"
		}
		return out
	case yaml.MappingNode:
		if len(n.Content)%2 != 0 {
			appendDiag(diags, Diagnostic{
				Path: formatSegments(path), Operation: operation, Reason: ReasonInvalidDocument,
				Position: positionOf(n), Message: "mapping has an odd number of content nodes",
			})
			return nil
		}
		active[n] = true
		defer delete(active, n)

		out := &yaml.Node{Kind: yaml.MappingNode, Tag: n.Tag}
		if out.Tag == "" {
			out.Tag = "!!map"
		}
		seenKeys := make([]*yaml.Node, 0, len(n.Content)/2)
		for i := 0; i < len(n.Content); i += 2 {
			keyNode := n.Content[i]
			valNode := n.Content[i+1]
			key := cloneValue(keyNode, path, active, operation, diags)
			if key == nil {
				continue
			}
			if key.Kind != yaml.ScalarNode {
				appendDiag(diags, Diagnostic{
					Path: formatSegments(path), Operation: operation, Reason: ReasonInvalidDocument,
					Position: positionOf(keyNode), Message: "mapping keys must be scalars",
				})
				continue
			}
			if isMergeKey(keyNode, key) {
				appendDiag(diags, Diagnostic{
					Path: formatSegments(appendPath(path, key.Value)), Operation: operation,
					Reason: ReasonUnsupportedMerge, Position: positionOf(keyNode),
					Message: "YAML merge keys are not supported",
				})
				continue
			}
			duplicate := false
			for _, prior := range seenKeys {
				if nodeEqual(prior, key) {
					duplicate = true
					break
				}
			}
			if duplicate {
				appendDiag(diags, Diagnostic{
					Path: formatSegments(appendPath(path, key.Value)), Operation: operation,
					Reason: ReasonDuplicateKey, Position: positionOf(keyNode),
					Message: "duplicate mapping key",
				})
				continue
			}
			seenKeys = append(seenKeys, key)
			val := cloneValue(valNode, appendPath(path, key.Value), active, operation, diags)
			if val == nil {
				continue
			}
			out.Content = append(out.Content, key, val)
		}
		return out
	case yaml.SequenceNode:
		active[n] = true
		defer delete(active, n)

		out := &yaml.Node{Kind: yaml.SequenceNode, Tag: n.Tag}
		if out.Tag == "" {
			out.Tag = "!!seq"
		}
		for _, item := range n.Content {
			cloned := cloneValue(item, path, active, operation, diags)
			if cloned != nil {
				out.Content = append(out.Content, cloned)
			}
		}
		return out
	default:
		appendDiag(diags, Diagnostic{
			Path: formatSegments(path), Operation: operation, Reason: ReasonInvalidDocument,
			Position: positionOf(n), Message: "unsupported YAML node kind",
		})
		return nil
	}
}

func isMergeKey(original, cloned *yaml.Node) bool {
	if original != nil && original.Tag == "!!merge" {
		return true
	}
	if cloned.Tag == "!!merge" {
		return true
	}
	if cloned.Kind == yaml.ScalarNode && cloned.Value == "<<" {
		plain := cloned.Style == 0
		if original != nil {
			plain = original.Style == 0
		}
		return plain
	}
	return false
}

func appendDiag(diags *Diagnostics, diag Diagnostic) {
	*diags = append(*diags, diag)
}

func appendPath(path []string, segment string) []string {
	return append(slices.Clone(path), segment)
}

// cloneCanonical deep-copies an already canonicalised node without diagnostics.
func cloneCanonical(n *yaml.Node) *yaml.Node {
	if n == nil {
		return nil
	}
	out := &yaml.Node{
		Kind:  n.Kind,
		Tag:   n.Tag,
		Value: n.Value,
		Style: n.Style,
	}
	for _, child := range n.Content {
		out.Content = append(out.Content, cloneCanonical(child))
	}
	return out
}

// nodeEqual compares parsed YAML values. Mapping key order is immaterial;
// scalar tags and list order matter. Style, comments and anchors are ignored.
func nodeEqual(a, b *yaml.Node) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.Kind != b.Kind || a.Tag != b.Tag {
		return false
	}
	switch a.Kind {
	case yaml.ScalarNode:
		return scalarEqual(a, b)
	case yaml.SequenceNode:
		if len(a.Content) != len(b.Content) {
			return false
		}
		for i := range a.Content {
			if !nodeEqual(a.Content[i], b.Content[i]) {
				return false
			}
		}
		return true
	case yaml.MappingNode:
		if len(a.Content) != len(b.Content) {
			return false
		}
		for i := 0; i < len(a.Content); i += 2 {
			idx := findKeyIndex(b, a.Content[i])
			if idx < 0 || !nodeEqual(a.Content[i+1], b.Content[idx+1]) {
				return false
			}
		}
		return true
	case yaml.AliasNode:
		return nodeEqual(a.Alias, b.Alias)
	default:
		return false
	}
}

// findKeyIndex returns the content index of a mapping key matching key.
func findKeyIndex(mapping, key *yaml.Node) int {
	if mapping == nil || mapping.Kind != yaml.MappingNode {
		return -1
	}
	for i := 0; i < len(mapping.Content); i += 2 {
		if nodeEqual(mapping.Content[i], key) {
			return i
		}
	}
	return -1
}

// findStringKey returns the content index of a string mapping key.
func findStringKey(mapping *yaml.Node, key string) int {
	if mapping == nil || mapping.Kind != yaml.MappingNode {
		return -1
	}
	for i := 0; i < len(mapping.Content); i += 2 {
		k := mapping.Content[i]
		if k.Kind == yaml.ScalarNode && k.Tag == "!!str" && k.Value == key {
			return i
		}
	}
	return -1
}

type lookupStatus int

const (
	lookupFound lookupStatus = iota
	lookupMissing
	lookupIncompatible
)

// lookupSource traverses mapping keys only and distinguishes a missing path
// from a non-mapping intermediate source segment.
func lookupSource(root *yaml.Node, segments []string) (*yaml.Node, lookupStatus) {
	if root == nil {
		return nil, lookupMissing
	}
	current := root
	for _, segment := range segments {
		if current.Kind != yaml.MappingNode {
			return nil, lookupIncompatible
		}
		idx := findStringKey(current, segment)
		if idx < 0 {
			return nil, lookupMissing
		}
		current = current.Content[idx+1]
	}
	return current, lookupFound
}

func isNullNode(n *yaml.Node) bool {
	return n != nil && n.Kind == yaml.ScalarNode && n.Tag == "!!null"
}

func isEmptyCollection(n *yaml.Node) bool {
	return n != nil && (n.Kind == yaml.MappingNode || n.Kind == yaml.SequenceNode) && len(n.Content) == 0
}

func newMappingNode() *yaml.Node {
	return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
}

func newStringKey(value string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value}
}

func keySegment(n *yaml.Node) string {
	if n == nil {
		return "<key>"
	}
	if n.Kind == yaml.ScalarNode {
		return n.Value
	}
	return "<key>"
}

// scalarEqual compares parsed scalar values with their types, while still
// treating different lexical spellings of the same value as equal.
func scalarEqual(a, b *yaml.Node) bool {
	if a.Tag != b.Tag {
		return false
	}
	var av, bv any
	if err := a.Decode(&av); err == nil {
		if err := b.Decode(&bv); err == nil {
			return reflect.DeepEqual(av, bv)
		}
	}
	return a.Value == b.Value
}
