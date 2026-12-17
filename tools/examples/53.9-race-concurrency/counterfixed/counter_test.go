package counterfixed

import (
	"sync"
	"testing"
)

// TestCounterParallel 与有竞态版本同构，只是换用原子计数。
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
		t.Fatalf("计数=%d，期望 8000", got)
	}
}
