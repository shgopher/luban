// 48.4 原理版：TTL 与双主窗口的蒙特卡洛
//
// 99% 的暂停 ≤200ms；1% 的暂停 1–30s（长 STW、VM 迁移、网络分区）
// follower 检测 0–200ms、竞选 0–100ms；新 leader 工作 0.5s 后写入，旧 leader 恢复 0.1s 后写入。
package main

import (
	"fmt"
	"math/rand"
)

func pause(r *rand.Rand) float64 {
	if r.Float64() < 0.99 {
		return r.Float64() * 0.2
	}
	return 1 + r.Float64()*29
}

func run(ttl float64, trials int) (elections, splits int, lat50, lat99 float64) {
	r := rand.New(rand.NewSource(42))
	var lats []float64
	for i := 0; i < trials; i++ {
		start := r.Float64() * 10 // 任期内随机时刻暂停
		p := pause(r)
		if p <= ttl {
			continue // 没触发选举
		}
		elections++
		detect := r.Float64() * 0.2 // follower 发现租约过期
		race := r.Float64() * 0.1   // 竞选 + CAS
		electionLat := ttl + detect + race
		lats = append(lats, electionLat)
		newWrite := start + electionLat + 0.5 // 新 leader 工作 0.5s 后写入
		oldWrite := start + p + 0.1           // 旧 leader 恢复后 0.1s 写入
		if oldWrite > newWrite {
			splits++
		}
	}
	for i := 1; i < len(lats); i++ {
		for j := i; j > 0 && lats[j] < lats[j-1]; j-- {
			lats[j], lats[j-1] = lats[j-1], lats[j]
		}
	}
	if len(lats) > 0 {
		lat50 = lats[len(lats)/2]
		lat99 = lats[int(float64(len(lats))*0.99)]
	}
	return
}

func main() {
	const trials = 200000
	fmt.Printf("%-7s %-10s %-12s %-12s %-12s\n", "TTL(s)", "触发选举", "选举P50", "选举P99", "选举后双主写")
	for _, ttl := range []float64{3, 5, 10} {
		e, s, p50, p99 := run(ttl, trials)
		fmt.Printf("%-7.0f %-10s %-12s %-12s %-12s\n", ttl,
			fmt.Sprintf("%.2f%%", float64(e)*100/trials),
			fmt.Sprintf("%.2fs", p50), fmt.Sprintf("%.2fs", p99),
			fmt.Sprintf("%.2f%%", float64(s)*100/float64(e)))
	}
}
