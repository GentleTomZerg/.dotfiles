package borrow

import (
	"fmt"
	"reflect"

	"gopkg.in/yaml.v3"
)

// decodeDoc decodes a base or cache document into its top-level map.
// Duplicate keys are tolerated with last-wins semantics, matching a cache's
// status as provider-owned data, and YAML merge keys are expanded.
func decodeDoc(name string, data []byte) (map[string]any, error) {
	if len(data) == 0 {
		return map[string]any{}, nil
	}
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil, fmt.Errorf("borrow: invalid %s document: %v", name, err)
	}
	if len(root.Content) == 0 {
		return map[string]any{}, nil
	}
	v := nodeToValue(root.Content[0])
	if v == nil {
		return map[string]any{}, nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("borrow: %s document is not a YAML mapping", name)
	}
	return m, nil
}

// nodeToValue converts a YAML node tree to plain Go values, expanding aliases
// and merge keys. Duplicate mapping keys are tolerated and the last one wins.
func nodeToValue(n *yaml.Node) any {
	n = resolveAlias(n)
	if n == nil {
		return nil
	}
	switch n.Kind {
	case yaml.MappingNode:
		var mergeSources []*yaml.Node
		var explicit []kv
		for i := 0; i+1 < len(n.Content); i += 2 {
			k := resolveAlias(n.Content[i])
			v := n.Content[i+1]
			if k == nil {
				continue
			}
			if k.Tag == "!!merge" || (k.Kind == yaml.ScalarNode && k.Value == "<<") {
				mergeSources = append(mergeSources, resolveAlias(v))
				continue
			}
			explicit = append(explicit, kv{k.Value, v})
		}
		out := map[string]any{}
		for _, ms := range mergeSources {
			if ms == nil {
				continue
			}
			var maps []*yaml.Node
			if ms.Kind == yaml.SequenceNode {
				for _, item := range ms.Content {
					maps = append(maps, resolveAlias(item))
				}
			} else {
				maps = append(maps, ms)
			}
			for _, src := range maps {
				sm, ok := nodeToValue(src).(map[string]any)
				if !ok {
					continue
				}
				for k, v := range sm {
					if _, exists := out[k]; !exists {
						out[k] = v
					}
				}
			}
		}
		for _, e := range explicit {
			out[e.key] = nodeToValue(e.val)
		}
		return out
	case yaml.SequenceNode:
		out := make([]any, 0, len(n.Content))
		for _, item := range n.Content {
			out = append(out, nodeToValue(item))
		}
		return out
	case yaml.ScalarNode:
		var v any
		if err := n.Decode(&v); err != nil {
			return n.Value
		}
		return v
	default:
		return nil
	}
}

func isEmptyCollection(v any) bool {
	switch t := v.(type) {
	case []any:
		return len(t) == 0
	case map[string]any:
		return len(t) == 0
	}
	return false
}

// combineValue lands cacheVal over baseVal according to mode.
func combineValue(m mode, cacheVal, baseVal any) any {
	if m == modeReplace {
		return cloneValue(cacheVal)
	}
	switch cv := cacheVal.(type) {
	case []any:
		combined := make([]any, 0, len(cv))
		combined = append(combined, cv...)
		if base, isSeq := baseVal.([]any); isSeq {
			combined = append(combined, base...)
		}
		out := make([]any, 0, len(combined))
		for _, item := range combined {
			dup := false
			for _, seen := range out {
				if reflect.DeepEqual(seen, item) {
					dup = true
					break
				}
			}
			if !dup {
				out = append(out, cloneValue(item))
			}
		}
		return out
	case map[string]any:
		merged := map[string]any{}
		if base, isMap := baseVal.(map[string]any); isMap {
			for k, v := range base {
				merged[k] = cloneValue(v)
			}
		}
		for k, v := range cv {
			merged[k] = cloneValue(v)
		}
		return merged
	default:
		return cloneValue(cacheVal)
	}
}

func renderOverlay(overlay map[string]any) ([]byte, error) {
	out, err := yaml.Marshal(overlay)
	if err != nil {
		return nil, fmt.Errorf("borrow: cannot render overlay: %v", err)
	}
	return out, nil
}
