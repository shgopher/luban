package main

// 原理版：不装 PostgreSQL、不装任何中间件，用一条"延迟线"还原跨地域复制的三个数字。
//
// 拓扑（数字取自本机实测所用的参数）：
//
//	leader ──── 单向 40ms（去程）────> replica（到达即可读）
//	   ^                                  │
//	   └────── 单向 40ms（回程 ack）───────┘
//
// 四种提交模式只差一件事：主库等到哪一步，才把"写成功"告诉客户端。

import (
	"fmt"
	"sort"
	"sync"
	"time"
)

const (
	oneWay    = 40 * time.Millisecond  // 单向延迟：洛阳→新加坡光纤下限 38.1ms
	localSync = 300 * time.Microsecond // 本地 WAL 刷盘
	nWrites   = 200                    // 写多少次
	gap       = 10 * time.Millisecond  // 两次写之间的间隔
)

// entry 是一条复制记录：sent 是它在主库提交的时刻，visAt 是它在副本上可读的时刻。
type entry struct {
	sent    time.Time
	arrived chan struct{} // 关闭 = 副本已收到并落盘
	mu      sync.Mutex
	visAt   time.Time // 零值 = 还没回放完
}

func (e *entry) waitVisible() time.Time {
	for {
		e.mu.Lock()
		v := e.visAt
		e.mu.Unlock()
		if !v.IsZero() {
			return v
		}
		time.Sleep(100 * time.Microsecond) // 读侧每 100µs 轮询一次副本
	}
}

// replicate 是那条网线：按"到达时刻 = 发出时刻 + 单向延迟"依次放出记录。
// 它是一条延迟线，不是一条一条 sleep——所以 10ms 一次的写不会互相排队。
func replicate(in chan *entry) {
	var q []*entry
	tick := time.NewTicker(100 * time.Microsecond)
	defer tick.Stop()
	for {
		if len(q) > 0 && !q[0].sent.Add(oneWay).After(time.Now()) {
			e := q[0]
			q = q[1:]
			e.mu.Lock()
			e.visAt = time.Now() // 副本上可读（真实系统里是 WAL 回放完成）
			e.mu.Unlock()
			close(e.arrived)
			continue
		}
		select {
		case e := <-in:
			q = append(q, e)
		case <-tick.C:
		}
	}
}

func pct(ds []time.Duration, p float64) time.Duration {
	i := int(float64(len(ds)) * p / 100)
	if i >= len(ds) {
		i = len(ds) - 1
	}
	return ds[i]
}

// run 跑一种提交模式，返回每次写的 (ack 延迟, 副本可见滞后)。
func run(mode string) (acks, stales []time.Duration) {
	in := make(chan *entry, 4096)
	go replicate(in)

	for i := 0; i < nWrites; i++ {
		t0 := time.Now()
		time.Sleep(localSync) // 本地 WAL 刷盘，四种模式都要付
		e := &entry{sent: time.Now(), arrived: make(chan struct{})}
		in <- e

		switch mode {
		case "async":
			// 默认同步级别：不等副本，立刻返回
		case "sync-on":
			<-e.arrived        // 等副本收到并落盘（去程）
			time.Sleep(oneWay) // 等 ack 回到主库（回程）
		case "remote-apply":
			<-e.arrived
			time.Sleep(oneWay)
			e.waitVisible() // 还要等回放完成；本例回放与落盘同时发生
		}
		acks = append(acks, time.Since(t0))

		// 这条写什么时候才在副本上可读：异步时滞后单向延迟，
		// 同步时它早于 ack 就可读——这正是两种模式的区别。
		stales = append(stales, e.waitVisible().Sub(e.sent))

		if d := gap - time.Since(t0); d > 0 {
			time.Sleep(d)
		}
	}
	sort.Slice(acks, func(a, b int) bool { return acks[a] < acks[b] })
	sort.Slice(stales, func(a, b int) bool { return stales[a] < stales[b] })
	return acks, stales
}

// lsnWait 模拟"写不全局同步、读之前按 LSN 等副本回放"的会话级读己之写。
func lsnWait() []time.Duration {
	in := make(chan *entry, 4096)
	go replicate(in)
	var waits []time.Duration
	for i := 0; i < nWrites; i++ {
		t0 := time.Now()
		time.Sleep(localSync)
		e := &entry{sent: time.Now(), arrived: make(chan struct{})}
		in <- e
		waitStart := time.Now()
		e.waitVisible() // 客户端拿着 LSN 来读，副本回放到这条才能返回
		waits = append(waits, time.Since(waitStart))
		if d := gap - time.Since(t0); d > 0 {
			time.Sleep(d)
		}
	}
	sort.Slice(waits, func(a, b int) bool { return waits[a] < waits[b] })
	return waits
}

func main() {
	fmt.Printf("拓扑: leader --单向 %v--> replica --单向 %v--> leader\n", oneWay, oneWay)
	fmt.Printf("每次写间隔 %v，共 %d 次\n\n", gap, nWrites)
	fmt.Println("mode            ack_p50    ack_p95    stale_p50   stale_p95   stale_max")
	for _, m := range []string{"async", "sync-on", "remote-apply"} {
		acks, stales := run(m)
		fmt.Printf("%-15s %8.2fms %8.2fms %10.2fms %10.2fms %10.2fms\n", m,
			ms(pct(acks, 50)), ms(pct(acks, 95)),
			ms(pct(stales, 50)), ms(pct(stales, 95)), ms(stales[len(stales)-1]))
	}
	waits := lsnWait()
	fmt.Printf("%-15s %8.2fms %8.2fms %10.2fms %10.2fms %10.2fms   # 这里量的是读侧等待\n", "lsn-wait",
		ms(pct(waits, 50)), ms(pct(waits, 95)),
		ms(pct(waits, 50)), ms(pct(waits, 95)), ms(waits[len(waits)-1]))
}

func ms(d time.Duration) float64 { return float64(d) / 1e6 }
