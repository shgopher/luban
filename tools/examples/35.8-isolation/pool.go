package main

import (
	"container/heap"
	"fmt"
	"sort"
)

// ---------- ① 线程池隔离 ----------

// 单位统一：微秒（1ms = 1000µs），避免浮点误差。
const (
	us         = int64(1)
	ms         = 1000 * us
	totalQPS   = 2000                    // 入口总 QPS
	endpoints  = 10                      // 10 个接口，各调一个不同的下游，各 200 QPS
	poolTotal  = 200                     // 线程总数固定 200：共享=一个 200 池，隔离=10 个 20 池
	queueTotal = 2000                    // 排队总容量固定 2000
	healthyRT  = 10 * ms                 // 健康下游 RT 10ms
	degradedRT = 3000 * ms               // 退化下游 RT 3s
	clientTO   = 1000 * ms               // 调用方超时 1s
	simEnd     = 6000 * ms               // 仿真 6s
	faultFrom  = 2000 * ms               // 2s 时第 0 个下游退化
	faultTo    = 5000 * ms               // 5s 恢复
	badEP      = 0                       // 故障接口编号
	arrival    = 1000000 * us / totalQPS // 2000 QPS = 每 500µs 一个请求
)

type req struct {
	ep     int
	arrive int64
	done   int64
	ok     bool
}

type pool struct {
	cap, maxQ int
	busy      int
	q         []*req // 有界 FIFO 队列
}

type ev struct {
	at  int64 // 完成时刻
	p   *pool
	job *req
}

type evHeap []*ev

func (h evHeap) Len() int            { return len(h) }
func (h evHeap) Less(i, j int) bool  { return h[i].at < h[j].at }
func (h evHeap) Swap(i, j int)       { h[i], h[j] = h[j], h[i] }
func (h *evHeap) Push(x interface{}) { *h = append(*h, x.(*ev)) }
func (h *evHeap) Pop() interface{} {
	old := *h
	n := len(old)
	e := old[n-1]
	*h = old[:n-1]
	return e
}

// rtFor：一次调用的 RT 由“它开始执行的那一刻”下游是否故障决定。
func rtFor(ep int, start int64) int64 {
	if ep == badEP && start >= faultFrom && start < faultTo {
		return degradedRT
	}
	return healthyRT
}

type metrics struct {
	accepted, rejected       int
	success                  int
	healthyServed            []int64 // 健康接口的服务端完成耗时（含客户端已超时的请求）
	healthyOK                []int64 // 健康接口里客户端真正等到结果的耗时
	healthyReject, healthyTO int
	fwTotal, fwOK            int // 故障窗口(2s-5s)内到达的健康接口请求数与成功数
	badTO                    int
	maxLat                   int64
}

func complete(e *ev, h *evHeap, m *metrics) {
	p, r := e.p, e.job
	r.done = e.at
	r.ok = e.at-r.arrive <= clientTO // 客户端 1s 就放弃，服务端线程仍然被占着
	if r.ep != badEP {
		m.healthyServed = append(m.healthyServed, e.at-r.arrive)
		if r.ok {
			m.healthyOK = append(m.healthyOK, e.at-r.arrive)
		} else {
			m.healthyTO++
		}
		if r.arrive >= faultFrom && r.arrive < faultTo {
			m.fwTotal++
			if r.ok {
				m.fwOK++
			}
		}
	} else if !r.ok {
		m.badTO++
	}
	if e.at-r.arrive > m.maxLat {
		m.maxLat = e.at - r.arrive
	}
	// 线程归还：队列里有下一个就用同一个线程接着跑
	if len(p.q) > 0 {
		nx := p.q[0]
		p.q = p.q[1:]
		heap.Push(h, &ev{at: e.at + rtFor(nx.ep, e.at), p: p, job: nx})
	} else {
		p.busy--
	}
}

func sim(isolated bool) metrics {
	pools := make([]*pool, endpoints)
	if isolated {
		for i := range pools {
			pools[i] = &pool{cap: poolTotal / endpoints, maxQ: queueTotal / endpoints}
		}
	} else {
		one := &pool{cap: poolTotal, maxQ: queueTotal} // 10 个接口共用同一个池、同一个队列
		for i := range pools {
			pools[i] = one
		}
	}
	var (
		h   evHeap
		m   metrics
		seq int
	)
	for t := int64(0); t < simEnd; t += arrival {
		// 结算所有已经完成的调用，线程还回池子
		for len(h) > 0 && h[0].at <= t {
			complete(heap.Pop(&h).(*ev), &h, &m)
		}
		ep := seq % endpoints
		seq++
		p := pools[ep]
		r := &req{ep: ep, arrive: t}
		switch {
		case p.busy < p.cap:
			p.busy++
			heap.Push(&h, &ev{at: t + rtFor(ep, t), p: p, job: r})
		case len(p.q) < p.maxQ:
			p.q = append(p.q, r) // 排队等线程
		default:
			// 队列满了：快速失败（拒绝），不占任何资源
			m.rejected++
			if ep != badEP {
				m.healthyReject++
				if t >= faultFrom && t < faultTo {
					m.fwTotal++
				}
			}
			r.done = t
			continue
		}
		m.accepted++
	}
	for len(h) > 0 {
		complete(heap.Pop(&h).(*ev), &h, &m)
	}
	m.success = m.accepted - m.healthyTO - m.badTO
	return m
}

func pctVal(xs []int64, p int) string {
	if len(xs) == 0 {
		return "-"
	}
	s := append([]int64(nil), xs...)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	return fmt.Sprintf("%dms", s[len(s)*p/100]/ms)
}

func runPool() {
	fmt.Printf("场景：%d 接口 × %d QPS = %d QPS，线程总数 %d，队列总容量 %d\n",
		endpoints, totalQPS/endpoints, totalQPS, poolTotal, queueTotal)
	fmt.Printf("     第 %d 个接口的下游在 2s–5s 之间 RT 从 10ms 涨到 3000ms，调用方超时 %dms\n\n",
		badEP, clientTO/ms)

	shared, iso := sim(false), sim(true)
	fmt.Printf("%-18s %8s %8s %8s %10s %10s\n",
		"方案", "受理", "拒绝", "成功率", "完成P99", "最大延迟")
	for _, row := range []struct {
		name string
		m    metrics
	}{{"共享池 (1×200)", shared}, {"分池 (10×20)", iso}} {
		rate := float64(row.m.success) / float64(totalQPS*6) * 100
		fmt.Printf("%-18s %8d %8d %7.1f%% %10s %10s\n",
			row.name, row.m.accepted, row.m.rejected, rate,
			pctVal(row.m.healthyServed, 99), pctVal([]int64{row.m.maxLat}, 99))
	}

	fmt.Println("\n健康接口（9 个，占流量 90%）的成功请求：")
	fmt.Printf("%-18s %10s %10s %14s %10s\n", "方案", "成功P50", "成功P99", "完成P99(含超时)", "队列拒绝")
	fmt.Printf("%-18s %10s %10s %14s %10d\n", "共享池 (1×200)",
		pctVal(shared.healthyOK, 50), pctVal(shared.healthyOK, 99),
		pctVal(shared.healthyServed, 99), shared.healthyReject)
	fmt.Printf("%-18s %10s %10s %14s %10d\n", "分池 (10×20)",
		pctVal(iso.healthyOK, 50), pctVal(iso.healthyOK, 99),
		pctVal(iso.healthyServed, 99), iso.healthyReject)

	fmt.Printf("\n故障接口（流量 10%%）自身：共享池超时 %d 次，分池超时 %d 次\n",
		shared.badTO, iso.badTO)
	fmt.Printf("健康接口被挤掉的成功请求：整个 6 秒共享池 %d 次、分池 %d 次；故障 3 秒窗口内共享池 %d 次、分池 %d 次\n",
		shared.healthyTO+shared.healthyReject, iso.healthyTO+iso.healthyReject,
		shared.fwTotal-shared.fwOK, iso.fwTotal-iso.fwOK)
	fmt.Printf("故障 3s 窗口内健康接口成功率：共享池 %.1f%%（%d/%d），分池 %.1f%%（%d/%d）\n",
		100*float64(shared.fwOK)/float64(shared.fwTotal), shared.fwOK, shared.fwTotal,
		100*float64(iso.fwOK)/float64(iso.fwTotal), iso.fwOK, iso.fwTotal)
}
