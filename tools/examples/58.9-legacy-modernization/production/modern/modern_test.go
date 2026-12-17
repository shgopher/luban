package main

import "testing"

func TestModernGolden(t *testing.T) {
	cases := []struct {
		amount int
		vip    bool
		want   int
	}{
		{5000, false, 5000}, {10000, false, 8000}, {10000, true, 7200},
		{15000, true, 11700}, {9999, true, 8999}, {0, false, 0},
	}
	for _, c := range cases {
		if got := modernPrice(c.amount, c.vip); got != c.want {
			t.Fatalf("modernPrice(%d,%v)=%d want %d", c.amount, c.vip, got, c.want)
		}
	}
}
