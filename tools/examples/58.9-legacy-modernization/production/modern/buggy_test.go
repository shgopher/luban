package main

import "testing"

// TestBuggyMode 锁住 BUGGY=1 的行为，证明它只用于演示失败路径：边界 10000 会漂移。
func TestBuggyMode(t *testing.T) {
	t.Setenv("BUGGY", "1")
	if got := priceOf(10000, false); got != 10000 {
		t.Fatalf("buggy priceOf(10000,false)=%d want 10000", got)
	}
}
