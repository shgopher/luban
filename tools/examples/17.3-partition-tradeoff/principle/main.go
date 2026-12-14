package main

// 分区期间的三种取舍：给定同一批少数派写，算清 CP、AP、有界队列各自的账。
// 输入固定：30 秒、200 QPS、其中 600 条落在 200 个热点 key 上（每 key 3 条并发）。

import (
	"fmt"
	"math"
)

func binom(n, k int) float64 {
	r := 1.0
	for i := 1; i <= k; i++ {
		r = r * float64(n-k+i) / float64(i)
	}
	return r
}

// quorumAvail：n 个副本、每次写要 q 个确认、单副本可用率 p 时，写成功的概率。
func quorumAvail(n, q int, p float64) float64 {
	sum := 0.0
	for k := q; k <= n; k++ {
		sum += binom(n, k) * math.Pow(p, float64(k)) * math.Pow(1-p, float64(n-k))
	}
	return sum
}

// enqueue：有界队列只收到上限，满了就明确拒绝，不默默堆积。
func enqueue(queued, cap int) (int, bool) {
	if queued >= cap {
		return queued, false
	}
	return queued + 1, true
}

func main() {
	const qps, seconds = 200, 30
	const total = qps * seconds
	const hotWrites, hotKeys, writesPerKey = 600, 200, 3
	const queueCap = 500

	fmt.Println("== 独立故障的账（q = n/2 + 1）==")
	for _, p := range []float64{0.99, 0.999} {
		for _, n := range []int{3, 5, 7} {
			q := n/2 + 1
			cp := quorumAvail(n, q, p)
			ap := 1 - math.Pow(1-p, float64(n))
			fmt.Printf("p=%.3f n=%d q=%d CP=%.6f AP=%.6f 差=%.4f 个百分点\n", p, n, q, cp, ap, (ap-cp)*100)
		}
	}

	counts := make(map[string]int)
	for i := 0; i < hotWrites; i++ {
		counts[fmt.Sprintf("hot:%03d", i%hotKeys)]++
	}
	lost := 0
	for _, c := range counts {
		lost += c - 1 // LWW 每 key 只留 1 条
	}
	cold := total - hotWrites
	queued, dropped := 0, 0
	for i := 0; i < total; i++ {
		var ok bool
		queued, ok = enqueue(queued, queueCap)
		if !ok {
			dropped++
		}
	}

	fmt.Println("\n== 30 秒分区窗口，少数派一共收到 6000 条写 ==")
	fmt.Printf("CP：接受 0，拒绝 %d\n", total)
	fmt.Printf("AP：接受 %d，冷 key 保留 %d，热 key %d 个各 %d 写 LWW 保留 %d，静默丢 %d，最终保留 %d\n",
		total, cold, hotKeys, writesPerKey, hotKeys, lost, cold+hotKeys)
	fmt.Printf("降级：队列上限 %d，入队 %d，溢出丢弃 %d\n", queueCap, queued, dropped)
}
