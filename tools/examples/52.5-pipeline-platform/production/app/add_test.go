package app

import "testing"

func TestSplitNegative(t *testing.T) {
	left, right := Split([]int{-3, -1, 0, 2})
	if len(left) != 2 || len(right) != 2 {
		t.Fatalf("got left=%v right=%v", left, right)
	}
}
