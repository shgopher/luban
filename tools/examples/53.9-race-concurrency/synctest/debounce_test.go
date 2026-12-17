package synctest

import (
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

// TestDebounceFiresOnce 在 synctest 气泡里把 30 秒防抖用 1 分钟假时间测完，
// 真实耗时接近 0.00 秒：气泡里的时间只在所有 goroutine 持久阻塞时才推进。
//
// 计数用 atomic.Int64：AfterFunc 的回调在另一条 goroutine 上执行，
// 气泡提供的是时间推进的确定性，不是内存可见性；读写共享计数仍需同步。
func TestDebounceFiresOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var calls atomic.Int64
		stop := Debounce(30*time.Second, func() { calls.Add(1) })
		defer stop()

		// 气泡里的 time.Sleep 走假时钟：跨过 1 分钟不需要真的等 1 分钟。
		time.Sleep(time.Minute)

		if got := calls.Load(); got != 1 {
			t.Fatalf("calls=%d，期望 1", got)
		}
	})
}
