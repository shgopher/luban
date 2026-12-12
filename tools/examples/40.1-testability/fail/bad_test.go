package bad

import (
	"testing"
	"time"
)

func TestExactTimeFails(t *testing.T) {
	want := time.Date(2026, 10, 24, 15, 0, 0, 0, time.UTC)
	got := Pay()
	if !got.PaidAt.Equal(want) {
		t.Fatalf("PaidAt = %v, want %v", got.PaidAt, want)
	}
}
