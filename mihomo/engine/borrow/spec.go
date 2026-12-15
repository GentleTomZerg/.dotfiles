package borrow

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// mode is how a borrowed value lands in the overlay.
type mode string

const (
	modeReplace mode = "replace"
	modeUnion   mode = "union"
)

func validMode(m mode) bool {
	return m == modeReplace || m == modeUnion
}

// entry is one rule inside a borrow block. to defaults to path.
type entry struct {
	path string
	to   string
	mode mode
}

// block is one borrow rule, keyed by provider name or "default".
type block struct {
	name    string
	entries []entry
}

// spec is the parsed borrow document.
type spec struct {
	blocks map[string]block
	order  []string
}

// parseSpec parses the borrow document and validates its structure. Fatal
// document-shape problems are returned as error; per-block problems are
// returned as diagnostic lines so they can be reported alongside
// cross-reference errors.
func parseSpec(data []byte) (*spec, []string, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil, nil, fmt.Errorf("borrow: invalid borrow spec: %v", err)
	}
	s := &spec{blocks: map[string]block{}}
	if len(root.Content) == 0 {
		return s, nil, nil
	}
	doc := resolveAlias(root.Content[0])
	if doc.Kind == yaml.ScalarNode && doc.Tag == "!!null" {
		return s, nil, nil
	}
	if doc.Kind != yaml.MappingNode {
		return nil, nil, fmt.Errorf("borrow: borrow spec is not a YAML mapping")
	}
	var errs []string
	pairs, dups := mappingPairs(doc)
	for _, k := range dups {
		errs = append(errs, fmt.Sprintf("borrow: duplicate key %s", k))
	}
	var borrowNode *yaml.Node
	for _, p := range pairs {
		if p.key == "borrow" {
			borrowNode = resolveAlias(p.val)
		}
	}
	if borrowNode == nil || (borrowNode.Kind == yaml.ScalarNode && borrowNode.Tag == "!!null") {
		return s, errs, nil
	}
	if borrowNode.Kind != yaml.MappingNode {
		return nil, nil, fmt.Errorf("borrow: borrow is not a map of provider blocks")
	}
	blocks, blockDups := mappingPairs(borrowNode)
	for _, k := range blockDups {
		errs = append(errs, fmt.Sprintf("borrow: duplicate block %s", k))
	}
	for _, bp := range blocks {
		name := bp.key
		blk := block{name: name}
		if _, exists := s.blocks[name]; !exists {
			s.blocks[name] = blk
			s.order = append(s.order, name)
		}
		node := resolveAlias(bp.val)
		if node == nil || node.Kind != yaml.MappingNode {
			errs = append(errs, fmt.Sprintf("borrow: borrow block for %s is not a map of path: mode", name))
			continue
		}
		entries, entryDups := mappingPairs(node)
		for _, k := range entryDups {
			errs = append(errs, fmt.Sprintf("borrow: duplicate path %s (borrow %s)", k, name))
		}
		for _, ep := range entries {
			if ep.key == "" {
				errs = append(errs, fmt.Sprintf("borrow: an entry has no path (borrow %s)", name))
				continue
			}
			e, entryErrs := parseEntry(name, ep)
			if len(entryErrs) > 0 {
				errs = append(errs, entryErrs...)
				continue
			}
			blk.entries = append(blk.entries, e)
		}
		s.blocks[name] = blk
	}
	return s, errs, nil
}

type kv struct {
	key string
	val *yaml.Node
}

// parseEntry interprets a rule entry: a scalar mode (short form) or a mapping
// with mode and optional to (long form).
func parseEntry(blockName string, p kv) (entry, []string) {
	node := resolveAlias(p.val)
	if node == nil || node.Kind == yaml.ScalarNode {
		m := "<missing>"
		if node != nil && node.Tag != "!!null" {
			m = node.Value
		}
		if !validMode(mode(m)) {
			return entry{}, []string{
				fmt.Sprintf("borrow: unknown mode %s for path %s (borrow %s)", m, p.key, blockName),
			}
		}
		return entry{path: p.key, to: p.key, mode: mode(m)}, nil
	}
	if node.Kind != yaml.MappingNode {
		return entry{}, []string{
			fmt.Sprintf("borrow: entry for path %s must be a mode or an operation map (borrow %s)", p.key, blockName),
		}
	}
	pairs, dups := mappingPairs(node)
	var errs []string
	for _, k := range dups {
		errs = append(errs, fmt.Sprintf("borrow: duplicate key %s for path %s (borrow %s)", k, p.key, blockName))
	}
	e := entry{path: p.key, to: p.key}
	m := "<missing>"
	for _, f := range pairs {
		switch f.key {
		case "mode":
			v := resolveAlias(f.val)
			if v != nil && v.Kind == yaml.ScalarNode && v.Tag != "!!null" {
				m = v.Value
			} else {
				m = "<missing>"
			}
		case "to":
			v := resolveAlias(f.val)
			if v == nil || v.Kind != yaml.ScalarNode || v.Tag != "!!str" || v.Value == "" {
				errs = append(errs, fmt.Sprintf("borrow: to for path %s must be a non-empty string (borrow %s)", p.key, blockName))
			} else {
				e.to = v.Value
			}
		default:
			errs = append(errs, fmt.Sprintf("borrow: unknown key %s for path %s (borrow %s)", f.key, p.key, blockName))
		}
	}
	if !validMode(mode(m)) {
		errs = append(errs, fmt.Sprintf("borrow: unknown mode %s for path %s (borrow %s)", m, p.key, blockName))
	}
	e.mode = mode(m)
	if len(errs) > 0 {
		return entry{}, errs
	}
	return e, nil
}

func resolveAlias(n *yaml.Node) *yaml.Node {
	for n != nil && n.Kind == yaml.AliasNode && n.Alias != nil {
		n = n.Alias
	}
	return n
}

// mappingPairs returns the effective keys of a mapping in document order,
// expanding YAML merge keys (<<) per the YAML merge spec. Duplicate explicit
// keys are returned separately so callers can format block-aware diagnostics
// instead of failing at the YAML decode step.
func mappingPairs(n *yaml.Node) ([]kv, []string) {
	n = resolveAlias(n)
	if n == nil || n.Kind != yaml.MappingNode {
		return nil, nil
	}
	var dups []string
	mergedVals := map[string]*yaml.Node{}
	mergedOrder := []string{}
	var mergeKeys []*yaml.Node
	type explicit struct {
		key string
		val *yaml.Node
	}
	var explicitList []explicit
	seen := map[string]bool{}

	for i := 0; i+1 < len(n.Content); i += 2 {
		k := resolveAlias(n.Content[i])
		v := resolveAlias(n.Content[i+1])
		if k == nil {
			continue
		}
		if k.Tag == "!!merge" || (k.Kind == yaml.ScalarNode && k.Value == "<<") {
			mergeKeys = append(mergeKeys, v)
			continue
		}
		if seen[k.Value] {
			dups = append(dups, k.Value)
			continue
		}
		seen[k.Value] = true
		explicitList = append(explicitList, explicit{k.Value, v})
	}
	for _, mv := range mergeKeys {
		mv = resolveAlias(mv)
		if mv == nil {
			continue
		}
		var sources []*yaml.Node
		if mv.Kind == yaml.SequenceNode {
			for _, item := range mv.Content {
				sources = append(sources, resolveAlias(item))
			}
		} else {
			sources = append(sources, mv)
		}
		for _, src := range sources {
			if src == nil || src.Kind != yaml.MappingNode {
				continue
			}
			sub, _ := mappingPairs(src)
			for _, p := range sub {
				if _, exists := mergedVals[p.key]; exists {
					continue
				}
				mergedVals[p.key] = p.val
				mergedOrder = append(mergedOrder, p.key)
			}
		}
	}
	out := make([]kv, 0, len(explicitList)+len(mergedOrder))
	explicitKeys := map[string]bool{}
	for _, e := range explicitList {
		explicitKeys[e.key] = true
		out = append(out, kv{e.key, e.val})
	}
	for _, k := range mergedOrder {
		if explicitKeys[k] {
			continue
		}
		out = append(out, kv{k, mergedVals[k]})
	}
	return out, dups
}

// knownList formats the known provider names for diagnostics.
func knownList(known []string) string {
	return strings.Join(known, ", ")
}

// crossRefErrors checks the spec against the known provider names and, when
// checkProvider is set, that the requested provider is known.
func (s *spec) crossRefErrors(known []string, provider string, checkProvider bool) []string {
	knownSet := map[string]bool{}
	for _, k := range known {
		knownSet[k] = true
	}
	var errs []string
	for _, name := range s.order {
		if name != "default" && !knownSet[name] {
			errs = append(errs, fmt.Sprintf("borrow: block %s names no known provider (known: %s)", name, knownList(known)))
		}
	}
	_, hasDefault := s.blocks["default"]
	for _, k := range known {
		if _, ok := s.blocks[k]; ok || hasDefault {
			continue
		}
		errs = append(errs, fmt.Sprintf("borrow: no borrow block for provider %s and no default", k))
	}
	if checkProvider && !knownSet[provider] {
		errs = append(errs, fmt.Sprintf("borrow: provider %s is not a known provider (known: %s)", provider, knownList(known)))
	}
	return errs
}

func (s *spec) resolveBlock(provider string) (block, Level) {
	if b, ok := s.blocks[provider]; ok {
		return b, LevelProvider
	}
	if b, ok := s.blocks["default"]; ok {
		return b, LevelDefault
	}
	return block{}, LevelDefault
}
