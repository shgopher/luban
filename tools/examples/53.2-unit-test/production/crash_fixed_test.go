//go:build fuzzfixed

package unitdemo

import "testing"

// FirstByte is the fixed version: it checks the empty string first.
// Enable with: go test -tags fuzzfixed -fuzz=FuzzFirstByteFixed
func FirstByteFixed(s string) byte {
	if len(s) == 0 {
		return 0
	}
	return s[0]
}

func FuzzFirstByteFixed(f *testing.F) {
	f.Add("apple")
	f.Add("banana")
	f.Add("")
	f.Fuzz(func(t *testing.T, s string) {
		_ = FirstByteFixed(s)
	})
}
