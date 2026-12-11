package main

import (
	"fmt"
	"math/rand"
)

type backend struct {
	capPerMs float64 // 每毫秒能处理多少请求
	q        float64 // 当前排队
	maxQ     float64
}

func (b *backend) process() {
	b.q -= min(b.q, b.capPerMs)
}

func main() {
	// 4 台后端：3 台 300 QPS，1 台只有 150 QPS（慢节点）
	mk := func() []*backend {
		return []*backend{{300.0 / 1000, 0, 0}, {300.0 / 1000, 0, 0}, {300.0 / 1000, 0, 0}, {150.0 / 1000, 0, 0}}
	}
	const durationMs = 10_000 // 10 秒，每秒 1000 请求
	rnd := rand.New(rand.NewSource(7))

	type result struct {
		name    string
		maxWait float64 // ms
		slowQ   float64
		slowMax float64
		over200 int
	}
	var results []result

	policies := []string{"轮询", "最少连接", "两次随机取优"}
	for _, policy := range policies {
		bs := mk()
		rr, over200 := 0, 0
		var maxWait float64
		for ms := 0; ms < durationMs; ms++ {
			var idx int
			switch policy {
			case "轮询":
				idx = rr % len(bs)
				rr++
			case "最少连接":
				idx = 0
				for i := 1; i < len(bs); i++ {
					if bs[i].q < bs[idx].q {
						idx = i
					}
				}
			case "两次随机取优":
				a, b := rnd.Intn(len(bs)), rnd.Intn(len(bs))
				idx = a
				if bs[b].q < bs[a].q {
					idx = b
				}
			}
			b := bs[idx]
			wait := b.q / b.capPerMs // 预计排队等待时间
			if wait > maxWait {
				maxWait = wait
			}
			if wait > 200 {
				over200++
			}
			b.q++
			if b.q > b.maxQ {
				b.maxQ = b.q
			}
			for _, x := range bs {
				x.process()
			}
		}
		results = append(results, result{policy, maxWait, bs[3].q, bs[3].maxQ, over200})
	}

	fmt.Printf("%-14s %10s %10s %8s %12s\n", "策略", "最大等待", "慢节点队列", "队列峰值", ">200ms 请求")
	for _, r := range results {
		fmt.Printf("%-14s %8.0fms %9.0f %9.0f %10d/10000\n", r.name, r.maxWait, r.slowQ, r.slowMax, r.over200)
	}

	// 连接复用：10 万 QPS 时短连接与长连接的握手成本
	qps, rttMs := 100_000.0, 0.5
	fmt.Printf("\n上游连接：%.0f 万 QPS，每次新建连接要 1 个 RTT（%.1fms）做 TCP 握手，TLS 再加 2 RTT\n",
		qps/10000, rttMs)
	fmt.Printf("   不复用：每秒 %.0f 万次握手 ≈ %.0f 个连接同时处于握手中\n",
		qps/10000, qps*rttMs/1000)
	const perBackend, backs = 200, 4
	fmt.Printf("   复用（每后端 %d 条长连接）：握手只发生 %d 次；代理自身的连接池上限 = %d 在途\n",
		perBackend, perBackend*backs, perBackend*backs)
}
