// Package realtime 是 synctest 的对照组：同样的"定时后触发"，用真实时钟就得真等。
package realtime

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestDebounceRealWait(t *testing.T) {
	start := time.Now()
	var calls atomic.Int64
	// 30ms 防抖 + 60ms 等待：比例与 synctest 那节 30s/1min 完全一致，只是整体缩小 1000 倍。
	timer := time.AfterFunc(30*time.Millisecond, func() { calls.Add(1) })
	defer timer.Stop()

	time.Sleep(60 * time.Millisecond) // 真实时钟：这段等待真的发生

	if calls.Load() != 1 {
		t.Fatalf("calls=%d，期望 1", calls.Load())
	}
	elapsed := time.Since(start)
	if elapsed < 60*time.Millisecond {
		t.Fatalf("墙钟耗时=%v，小于等待时间 60ms", elapsed)
	}
	t.Logf("真实等待墙钟耗时=%v（30s/1min 的 1000 倍缩小版）", elapsed)
}
