package main

// 原理版：5 节点选举的简化模型。
// 固定超时会让所有节点同时自称候选；随机超时把最早醒来者拉开。
// 输入：超时策略与 RTT；输出：10000 次试验的首轮成功率、平均轮数、P50/P99。
import (
	"fmt"
	"math/rand"
	"sort"
)

const (
	n        = 5
	base     = 1000.0
	maxRound = 20
)

func trial(r *rand.Rand, randomized bool, rtt float64) (bool, int, float64) {
	elapsed := 0.0
	for round := 1; round <= maxRound; round++ {
		t := make([]float64, n)
		min := 1e18
		for i := range t {
			if randomized {
				t[i] = base * (1 + r.Float64()) // [1000, 2000)
			} else {
				t[i] = base
			}
			if t[i] < min {
				min = t[i]
			}
		}
		votes := make([]int, n)
		for i, x := range t {
			if x <= min+rtt {
				votes[i]++ // 在最早请求到达前也超时 → 自己也成了候选，投自己
			}
		}
		for j := 0; j < n; j++ {
			if t[j] <= min+rtt {
				continue // 候选不投别人
			}
			best, bestAt := -1, 1e18
			for i, x := range t {
				if x <= min+rtt {
					at := x + (rtt/2)*(0.5+r.Float64()) // 单程延迟带抖动
					if at < bestAt {
						best, bestAt = i, at
					}
				}
			}
			if best >= 0 {
				votes[best]++
			}
		}
		for _, v := range votes {
			if v >= n/2+1 {
				return true, round, elapsed + min + rtt
			}
		}
		elapsed += min + rtt
	}
	return false, maxRound, elapsed
}

func main() {
	scenarios := []struct {
		name       string
		randomized bool
		rtt        float64
	}{
		{"固定超时（都 1000ms）", false, 1},
		{"随机超时 1000–2000ms，RTT=1ms", true, 1},
		{"随机超时 1000–2000ms，RTT=30ms", true, 30},
		{"随机超时 1000–2000ms，RTT=100ms", true, 100},
	}
	fmt.Println("| 场景 | 首轮选出 leader | 平均轮数 | 选举耗时 P50 | 选举耗时 P99 |")
	fmt.Println("|---|---|---|---|---|")
	for _, s := range scenarios {
		r := rand.New(rand.NewSource(42))
		first, rounds := 0, 0
		times := []float64{}
		for i := 0; i < 10000; i++ {
			ok, round, el := trial(r, s.randomized, s.rtt)
			if ok && round == 1 {
				first++
			}
			rounds += round
			times = append(times, el)
		}
		sort.Float64s(times)
		fmt.Printf("| %s | %.1f%% | %.2f | %.0fms | %.0fms |\n",
			s.name, float64(first)/100, float64(rounds)/10000, times[5000], times[9900])
	}
}
