package borrow

import "strings"

// dottedPath splits a dotted path into its segments.
func dottedPath(path string) []string {
	return strings.Split(path, ".")
}

// lookup reads the value at path from doc. Missing or non-map intermediates
// yield nil.
func lookup(doc map[string]any, path []string) any {
	var cur any = doc
	for _, seg := range path {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur, ok = m[seg]
		if !ok {
			return nil
		}
	}
	return cur
}

// setPath writes val at path in doc, creating intermediate maps as needed.
func setPath(doc map[string]any, path []string, val any) {
	cur := doc
	for _, seg := range path[:len(path)-1] {
		next, ok := cur[seg].(map[string]any)
		if !ok {
			next = map[string]any{}
			cur[seg] = next
		}
		cur = next
	}
	cur[path[len(path)-1]] = val
}

// cloneValue copies a decoded YAML value so values shared with base or cache
// never alias into the overlay.
func cloneValue(v any) any {
	switch t := v.(type) {
	case map[string]any:
		m := make(map[string]any, len(t))
		for k, vv := range t {
			m[k] = cloneValue(vv)
		}
		return m
	case []any:
		s := make([]any, len(t))
		for i, vv := range t {
			s[i] = cloneValue(vv)
		}
		return s
	default:
		return v
	}
}
