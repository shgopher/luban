//go:build !broken

package unitdemo

import (
	"fmt"
	"strconv"
	"strings"
)

// ParseAmount turns "19.90" into 1990 cents. This is the function under test.
func ParseAmount(s string) (int64, error) {
	parts := strings.Split(s, ".")
	if len(parts) > 2 || parts[0] == "" {
		return 0, fmt.Errorf("bad amount %q", s)
	}
	yuan, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || yuan < 0 {
		return 0, fmt.Errorf("bad amount %q", s)
	}
	cents := int64(0)
	if len(parts) == 2 {
		if len(parts[1]) == 0 || len(parts[1]) > 2 {
			return 0, fmt.Errorf("bad amount %q", s)
		}
		for _, r := range parts[1] {
			if r < '0' || r > '9' {
				return 0, fmt.Errorf("bad amount %q", s)
			}
		}
		if len(parts[1]) == 1 {
			parts[1] += "0"
		}
		cents, err = strconv.ParseInt(parts[1], 10, 64)
		if err != nil {
			return 0, fmt.Errorf("bad amount %q", s)
		}
	}
	return yuan*100 + cents, nil
}
