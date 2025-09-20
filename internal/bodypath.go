package internal

import (
	"strconv"
)

// WalkDot walks a map[string]any using a split dot path. It supports
// arrays by using numeric segments like "items.0.price".
//
// Parameters:
//   - root: The root map.
//   - parts: The parts.
//
// Returns:
//   - any: The value.
//   - bool: Whether the value is found.
func WalkDot(root map[string]any, parts []string) (any, bool) {
	var cur any = root
	for _, seg := range parts {
		switch node := cur.(type) {
		case map[string]any:
			v, ok := node[seg]
			if !ok {
				return nil, false
			}
			cur = v
		case []any:
			ix, err := strconv.Atoi(seg)
			if err != nil || ix < 0 || ix >= len(node) {
				return nil, false
			}
			cur = node[ix]
		default:
			return nil, false
		}
	}
	return cur, true
}
