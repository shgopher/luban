package unitdemo

import "strings"

// Normalize trims a tag and lowercases it. Fuzz target checks it never panics.
func Normalize(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}
