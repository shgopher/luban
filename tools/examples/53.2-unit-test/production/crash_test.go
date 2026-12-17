//go:build fuzzbug

package unitdemo

import "testing"

// FirstByte has a real bug: it indexes s[0] without checking for empty input.
// The seed corpus is non-empty, but fuzzing discovers the empty string and
// reports a panic. Enable with: go test -tags fuzzbug -fuzz=FuzzFirstByte
func FirstByte(s string) byte {
	return s[0]
}

func FuzzFirstByte(f *testing.F) {
	f.Add("apple")
	f.Add("banana")
	f.Fuzz(func(t *testing.T, s string) {
		_ = FirstByte(s)
	})
}
