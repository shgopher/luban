package main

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

type testCase struct {
	name    string
	in      string
	want    int64
	wantErr bool
}

func main() {
	cases := []testCase{
		{"两位小数", "19.90", 1990, false},
		{"一位小数", "19.9", 1990, false},
		{"整数", "19", 1900, false},
		{"零", "0", 0, false},
		{"负数", "-1", 0, true},
		{"科学计数法", "1e3", 0, true},
	}
	failed := 0
	for _, c := range cases {
		got, err := ParseAmount(c.in)
		badErr := (err != nil) != c.wantErr
		if got != c.want || badErr {
			failed++
			fmt.Printf("FAIL  %-10s in=%q got=%d err=%v want=%d wantErr=%v\n", c.name, c.in, got, err, c.want, c.wantErr)
			continue
		}
		fmt.Printf("PASS  %-10s in=%q got=%d\n", c.name, c.in, got)
	}
	fmt.Printf("\n表驱动小运行器：%d 组用例，%d 组失败\n", len(cases), failed)
}
