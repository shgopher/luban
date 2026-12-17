//go:build broken

package unitdemo

import (
	"strconv"
	"strings"
)

// ParseAmount is a deliberately broken variant used to show a real failing
// test. It forgets to reject negative numbers, so TestParseAmount/负数 fails.
// Enable with: go test -tags broken ./...
func ParseAmount(s string) (int64, error) {
	parts := strings.Split(s, ".")
	yuan, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, err
	}
	return yuan * 100, nil
}
