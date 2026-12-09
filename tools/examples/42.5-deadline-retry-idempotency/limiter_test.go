package main

import (
	"testing"
	"time"
)

// TestRatioLimiterStopsAt111 固定“分母是总尝试数”这个口径：
// 1000 个初始请求，ratio=0.1，最多放行 111 次重试；112 次是 112/1112=10.07%，超线。
func TestRatioLimiterStopsAt111(t *testing.T) {
	l := newRatioLimiter(0.1, 10*time.Second)
	for i := 0; i < 1000; i++ {
		l.recordInitial()
	}
	allowed := 0
	for l.allowRetry() {
		allowed++
	}
	if allowed != 111 {
		t.Fatalf("allowed=%d, want 111", allowed)
	}
	total := 1000 + allowed
	if got := float64(allowed) / float64(total); got >= 0.1 {
		t.Fatalf("ratio=%.4f, want < 0.1", got)
	}
}
