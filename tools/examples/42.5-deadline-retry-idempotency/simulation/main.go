package main

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"
)

const (
	clientBudget = 250 * time.Millisecond // 用户愿意等的总预算
	hopWork      = 100 * time.Millisecond // 每一跳的处理耗时
)

// hop 模拟一跳 RPC：要么在 work 后完成，要么被 ctx 取消。
// wasted 记录“客户端已经放弃之后，这一跳还干了多久”。
func hop(ctx context.Context, clientDeadline time.Time, wasted *int64) (bool, error) {
	start := time.Now()
	select {
	case <-time.After(hopWork):
		if done := time.Now(); done.After(clientDeadline) {
			from := start
			if clientDeadline.After(from) {
				from = clientDeadline
			}
			atomic.AddInt64(wasted, int64(done.Sub(from)/time.Millisecond))
		}
		return true, nil
	case <-ctx.Done():
		return false, ctx.Err()
	}
}

// run 跑三跳。fresh=true 时每跳新建 300ms 超时；false 时从客户端 ctx 派生，
// 父 ctx 只有 250ms，子 ctx 的 300ms 会被父 ctx 夹住——这就是传播。
func run(fresh bool) int64 {
	clientDeadline := time.Now().Add(clientBudget)
	base := context.Background()
	if !fresh {
		var cancel context.CancelFunc
		base, cancel = context.WithTimeout(base, clientBudget)
		defer cancel()
	}

	var wasted int64
	for i := 1; i <= 3; i++ {
		ctx, cancel := context.WithTimeout(base, 300*time.Millisecond)
		done, err := hop(ctx, clientDeadline, &wasted)
		cancel()
		if !done {
			fmt.Printf("  第 %d 跳被取消: %v\n", i, err)
			break
		}
		if fresh {
			fmt.Printf("  第 %d 跳完成\n", i)
		} else {
			fmt.Printf("  第 %d 跳完成（剩余预算 %v）\n", i, time.Until(clientDeadline).Round(time.Millisecond))
		}
	}
	return wasted
}

func main() {
	fmt.Println("=== 场景 1：每跳独立超时 300ms（不传播 deadline）===")
	fmt.Printf("  结果：客户端 250ms 已放弃，下游仍跑完 → 白做 %d ms\n\n", run(true))

	fmt.Println("=== 场景 2：从客户端 ctx 派生（传播 deadline）===")
	fmt.Printf("  结果：最后一跳在截止时刻被取消 → 白做 %d ms\n", run(false))
}
