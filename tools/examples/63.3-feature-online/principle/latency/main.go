package main

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

// 50 个特征分在三处：10 个本地上下文、30 个在线 KV、10 个下游服务。
// per 是“取一个特征一次往返”的耗时；batch 表示一个请求能顺带拿多个 key。
type source struct {
	name  string
	count int
	per   time.Duration
	batch bool
}

var sources = []source{
	{"本地上下文", 10, 50 * time.Microsecond, true},
	{"在线 KV", 30, 1200 * time.Microsecond, true},
	{"下游服务", 10, 8 * time.Millisecond, false},
}

var trips int64 // 真实发生的往返次数（一次 GET / 一次 MGET / 一次 RPC 都算 1）

func roundTrip(d time.Duration) {
	atomic.AddInt64(&trips, 1)
	time.Sleep(d)
}

// runSerial：50 个特征一个一个取——每个特征都等一次往返。
func runSerial() time.Duration {
	atomic.StoreInt64(&trips, 0)
	start := time.Now()
	for _, s := range sources {
		for i := 0; i < s.count; i++ {
			roundTrip(s.per)
		}
	}
	return time.Since(start)
}

// runParallel：三个来源各一个 goroutine 同时取；源内能批量的只发一次，
// mergeDownstream=true 时把 10 次下游调用合成 1 次批量 RPC。
func runParallel(mergeDownstream bool) time.Duration {
	atomic.StoreInt64(&trips, 0)
	start := time.Now()
	var wg sync.WaitGroup
	for _, s := range sources {
		wg.Add(1)
		go func(s source) {
			defer wg.Done()
			if s.batch || mergeDownstream {
				roundTrip(s.per) // 一次批量请求：MGET 或一次批量 RPC
				return
			}
			for i := 0; i < s.count; i++ {
				roundTrip(s.per) // 只能一个个调
			}
		}(s)
	}
	wg.Wait()
	return time.Since(start)
}

// budgets 是纸笔也能算的三个数，和上面两种跑法一一对应。
func budgets() (serial, parallel, merged time.Duration) {
	for _, s := range sources {
		total := time.Duration(s.count) * s.per
		serial += total
		cost := total // 不能批量：源内一个个取
		if s.batch {
			cost = s.per // 能批量：源内只发一次
		}
		if cost > parallel {
			parallel = cost
		}
		if s.per > merged { // 全部来源都能一次拿完
			merged = s.per
		}
	}
	return
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

func main() {
	fmt.Println("=== 手算（来自同一张 sources 表）===")
	for _, s := range sources {
		total := time.Duration(s.count) * s.per
		if s.batch {
			fmt.Printf("%-8s %d × %.2fms = %.1fms；批量后 1 次 = %.2fms\n",
				s.name, s.count, ms(s.per), ms(total), ms(s.per))
		} else {
			fmt.Printf("%-8s %d × %.2fms = %.1fms；不支持批量\n",
				s.name, s.count, ms(s.per), ms(total))
		}
	}
	serialBudget, parallelBudget, mergedBudget := budgets()
	fmt.Printf("串行 = %.1fms；按源并行+批量 = %.1fms；再合并下游 = %.1fms\n\n",
		ms(serialBudget), ms(parallelBudget), ms(mergedBudget))

	fmt.Println("=== 实跑（每次往返 time.Sleep 模拟耗时，同时数真实往返次数）===")
	for _, c := range []struct {
		name   string
		budget time.Duration
		run    func() time.Duration
	}{
		{"串行", serialBudget, runSerial},
		{"按源并行+批量", parallelBudget, func() time.Duration { return runParallel(false) }},
		{"并行+合并下游", mergedBudget, func() time.Duration { return runParallel(true) }},
	} {
		d := c.run()
		fmt.Printf("%-16s 预算 %6.1fms  往返 %2d 次  实测 %7.1fms\n",
			c.name, ms(c.budget), atomic.LoadInt64(&trips), ms(d))
	}
	fmt.Println("注：预算 = 往返次数 × 每次往返耗时；实测列是墙钟时间，宿主机忙时会明显大于预算。")
}
