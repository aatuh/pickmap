package internal

import "strings"

// Program holds pre-split dot paths for faster body lookups.
// This is a light scaffold for future expansion (MMAP walks, etc.).
type Program struct {
	Paths map[string][]string // fieldKey -> split dot path
}

// SplitDot compiles "a.b.0.c" into ["a","b","0","c"].
//
// Parameters:
//   - p: The path.
//
// Returns:
//   - []string: The split dot path.
func SplitDot(p string) []string {
	if p == "" {
		return nil
	}
	parts := strings.Split(p, ".")
	out := make([]string, 0, len(parts))
	for _, s := range parts {
		s = strings.TrimSpace(s)
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}
