package internal

import (
	"strings"
)

// getByDotPath walks a body map using a dot path. Falls back to simple
// string split when no cache is present. You can replace this with a
// per-config program cache later if desired.
//
// Parameters:
//   - root: The root map.
//   - dot: The dot path.
//
// Returns:
//   - any: The value.
//   - bool: Whether the value is found.
func GetByDotPath(root map[string]any, dot string) (any, bool) {
	if root == nil {
		return nil, false
	}
	parts := SplitDot(dot)
	return WalkDot(root, parts)
}

// isEmpty treats "", nil, empty slice as empty.
//
// Parameters:
//   - v: The value.
//
// Returns:
//   - bool: Whether the value is empty.
func IsEmpty(v any) bool {
	if v == nil {
		return true
	}
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x) == ""
	case []string:
		return len(x) == 0
	case []any:
		return len(x) == 0
	default:
		return false
	}
}
