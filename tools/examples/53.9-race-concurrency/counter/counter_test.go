package counter

import (
	"sync"
	"testing"
)

// TestCounterParallel 起 8 个 goroutine 各加 1000 次，再用 WaitGroup 等齐。
// start channel 是起跑线：所有 goroutine 就绪后一起放行，放大交错机会。
func TestCounterParallel(t *testing.T) {
	var c Counter
	start := make(chan struct{})
	var wg sync.WaitGroup

	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for j := 0; j < 1000; j++ {
				c.Inc()
			}
		}()
	}
	close(start)
	wg.Wait()

	if got := c.N(); got != 8000 {
		t.Fatalf("计数=%d，期望 8000：发生了丢更新", got)
	}
}
