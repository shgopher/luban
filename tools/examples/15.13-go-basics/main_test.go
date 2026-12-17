package main

import "testing"

func TestSumAndFindUser(t *testing.T) {
	if got := Sum([]int{1, 2, 3}); got != 6 {
		t.Fatalf("Sum = %d, want 6", got)
	}
	if err := FindUser(999); err == nil || !contains(err.Error(), "not found") {
		t.Fatalf("FindUser error = %v", err)
	}
}

func BenchmarkSum(b *testing.B) {
	xs := []int{1, 2, 3, 4, 5, 6, 7, 8}
	for i := 0; i < b.N; i++ {
		_ = Sum(xs)
	}
}

func FuzzNormalize(f *testing.F) {
	f.Add("  go   web\twasm ")
	f.Fuzz(func(t *testing.T, s string) {
		got := Normalize(s)
		if got != Normalize(got) {
			t.Fatalf("not idempotent: %q", got)
		}
	})
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}