package synctest

import (
	"testing"
	"testing/synctest"
	"time"
)

// TestBubbleTimeWarp 展示气泡时间可被"瞬间推进"：sleep 2 秒的逻辑，
// 在气泡外要真等 2 秒，在气泡里由 synctest 立即推进。
func TestBubbleTimeWarp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		time.Sleep(2 * time.Second)
		elapsed := time.Since(start)
		// 墙钟上近似 0 秒，气泡内逻辑上正好过了 2 秒。
		if elapsed != 2*time.Second {
			t.Fatalf("气泡内经过=%v，期望 2s", elapsed)
		}
	})
}
