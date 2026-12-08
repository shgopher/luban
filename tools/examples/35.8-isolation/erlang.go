package main

import "fmt"

// ---------- Erlang-C：正文那张表的可复现口径 ----------

// erlangC 返回“所有线程都忙、新请求要排队”的概率。
// 前提是 a < c；a >= c 时队列无界增长，公式不适用，返回 ok=false。
func erlangC(c int, a float64) (p float64, ok bool) {
	if a >= float64(c) {
		return 0, false
	}
	term := 1.0 // a^k / k!，从 k=0 开始
	sum := 0.0
	for k := 0; k < c; k++ {
		if k > 0 {
			term *= a / float64(k)
		}
		sum += term // Σ(k=0..c-1) a^k/k!
	}
	term *= a / float64(c) // 现在 term = a^c/c!
	top := term * float64(c) / (float64(c) - a)
	return top / (sum + top), true
}

func runErlang() {
	fmt.Println("Erlang-C：c 个线程、负载 a erlang 时，新请求要排队的概率")
	fmt.Printf("%-6s %-8s %-12s %-10s %s\n", "c", "a", "P(排队)", "ρ", "平均排队")
	cases := []struct {
		c int
		a float64
	}{
		{20, 2}, {20, 8}, {20, 16}, {20, 19.9},
		{200, 20}, {200, 34}, {20, 20}, {200, 218},
	}
	for _, tc := range cases {
		rho := tc.a / float64(tc.c)
		p, ok := erlangC(tc.c, tc.a)
		if !ok {
			fmt.Printf("%-6d %-8.0f %-12s %-10.2f %s\n", tc.c, tc.a,
				"公式不适用", rho, "队列无界增长")
			continue
		}
		// Wq = P × W / (c-a)，W=10ms（单请求占用时间）
		wq := p * 0.010 / (float64(tc.c) - tc.a) * 1000
		fmt.Printf("%-6d %-8.1f %-12.4g %-10.3f %.2fms\n", tc.c, tc.a, p, rho, wq)
	}
}
