package payment

import (
	"sync"
	"testing"
)

// countingGateway 故意不加锁，用来演示共享状态会让 -race 报错。
type countingGateway struct{ n int }

func (g *countingGateway) Charge(orderID string, amount int64) (string, error) {
	g.n++
	return "txn-race", nil
}

func TestSharedFakeWithoutMutex(t *testing.T) {
	if testing.Short() {
		t.Skip("CI 资源不足时用 -short 跳过竞态用例")
	}
	g := &countingGateway{}
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				_, _ = g.Charge("A1004", 1000)
			}
		}()
	}
	wg.Wait()
	if g.n != 400 {
		t.Fatalf("n = %d, want 400", g.n)
	}
}
