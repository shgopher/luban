package main

import (
	"container/heap"
	"fmt"
)

// 重连风暴：10 万客户端切主后一起重连。
// 服务端每秒只能完成 5000 次握手；SYN 队列 4096；握手失败的客户端 1s 后重试。
const (
	clients     = 100000
	acceptPerMs = 5 // 5000 次握手 / 秒 = 5 次 / 毫秒
	backlog     = 4096
	retryMs     = 1000
	horizonMs   = 300000
)

type timeHeap []int64

func (h timeHeap) Len() int            { return len(h) }
func (h timeHeap) Less(i, j int) bool  { return h[i] < h[j] }
func (h timeHeap) Swap(i, j int)       { h[i], h[j] = h[j], h[i] }
func (h *timeHeap) Push(x interface{}) { *h = append(*h, x.(int64)) }
func (h *timeHeap) Pop() interface{} {
	old := *h
	n := len(old)
	v := old[n-1]
	*h = old[:n-1]
	return v
}

type stormResult struct {
	name     string
	accepted int
	dropped  int
	peakQLen int
	finishMs int64
}

// runStorm 用毫秒虚拟时钟跑一遍：每个客户端按自己的到达时间尝试一次，
// 队列有空位就排队等握手，队列满就丢 SYN、1 秒后重试。
func simulateStorm(name string, jitterMs int64) stormResult {
	r := stormResult{name: name}
	var h timeHeap
	for i := 0; i < clients; i++ {
		// 固定输入：均匀铺开，不用随机数，重跑一致
		h = append(h, int64(i)*jitterMs/clients)
	}
	heap.Init(&h)

	qLen := 0
	for t := int64(0); t <= horizonMs && r.accepted < clients; t++ {
		for h.Len() > 0 && h[0] == t {
			heap.Pop(&h)
			if qLen < backlog {
				qLen++ // 进 SYN 队列，接下来几个毫秒被握手
				r.accepted++
			} else {
				r.dropped++
				heap.Push(&h, t+retryMs) // 1s 后重试
			}
		}
		if qLen > r.peakQLen {
			r.peakQLen = qLen
		}
		// 服务端每秒完成 5000 次握手：队列每毫秒被取走 5 个
		for k := 0; k < acceptPerMs && qLen > 0; k++ {
			qLen--
		}
		if r.accepted == clients && r.finishMs == 0 {
			r.finishMs = t
		}
	}
	return r
}

func runStorm() {
	fmt.Println("场景：10 万客户端切主后重连；服务端 5000 次握手/s；连接队列 4096；失败 1s 后重试")
	fmt.Println()
	rows := []stormResult{
		simulateStorm("无 jitter（一起上）", 0),
		simulateStorm("jitter 0–30s", 30000),
		simulateStorm("jitter 0–10s（铺不开）", 10000),
	}
	fmt.Printf("%-26s %12s %14s %10s %10s\n", "方案", "重连完成", "丢 SYN 次数", "队列峰值", "完成耗时")
	for _, r := range rows {
		fmt.Printf("%-26s %8d/10万 %12d %10d %9.1fs\n",
			r.name, r.accepted, r.dropped, r.peakQLen, float64(r.finishMs)/1000)
	}

	// 缓存：切主后全冷，DB 从 250 QPS 涨到 5000 QPS；DB 能力 1000 QPS。
	const (
		totalQPS = 5000
		hitRate  = 0.95
		dbCap    = 1000
		coldSec  = 30
	)
	baseDB := float64(totalQPS) * (1 - hitRate)
	fmt.Printf("\n缓存全冷：%d QPS × 命中率 %.0f%% → DB 平时 %.0f QPS；冷启动后 %d QPS（%.0f 倍，DB 能力 %d QPS）\n",
		totalQPS, hitRate*100, baseDB, totalQPS, float64(totalQPS)/baseDB, dbCap)
	coldExtra := (float64(totalQPS) - baseDB) * coldSec
	// 预热：10 秒内命中率从 0 线性升到 90%，之后回到 95%
	var warmExtra float64
	for s := 1; s <= 10; s++ {
		hit := 0.09 * float64(s)
		warmExtra += float64(totalQPS)*(1-hit) - baseDB
	}
	warmExtra += (float64(totalQPS)*(1-hitRate) - baseDB) * 20 // 后 20 秒已回到常态
	fmt.Printf("不预热：%d 秒内多打 %s 次查询（DB 超载 %d 秒）；预热 10s 线性升到 90%%、之后回 95%%：多打 %s 次\n",
		coldSec, thousands(int64(coldExtra)), coldSec, thousands(int64(warmExtra)))
	fmt.Printf("差值 %s 次，就是预热脚本值不值的那笔账。\n", thousands(int64(coldExtra-warmExtra)))
}

// thousands 给整数加千分位，输出好读。
func thousands(n int64) string {
	s := fmt.Sprintf("%d", n)
	out := ""
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			out += ","
		}
		out += string(c)
	}
	return out
}
