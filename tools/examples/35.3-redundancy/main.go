package main

import (
	"fmt"
	"math"
	"time"
)

// binom 返回 C(n,k) · p^k · (1−p)^(n−k)。
// 这里 p 是“坏一台”的概率，所以第一项 C(n,k) 数的是“哪 k 台坏”。
func binom(n, k int, p float64) float64 {
	c := 1.0
	for i := 0; i < k; i++ {
		c = c * float64(n-i) / float64(i+1)
	}
	return c * math.Pow(p, float64(k)) * math.Pow(1-p, float64(n-k))
}

// clusterAvail：n 台、单台可用性 a、最多容忍 m 台同时坏。
func clusterAvail(n, m int, a float64) float64 {
	pFail, s := 1-a, 0.0
	for k := 0; k <= m; k++ {
		s += binom(n, k, pFail)
	}
	return s
}

// overload：基线利用率 u、n 台里坏 m 台后，幸存节点的利用率。
func overload(u float64, n, m int) float64 { return u * float64(n) / float64(n-m) }

// yearDown 把可用性换成一年停机时长。
func yearDown(a float64) time.Duration {
	return time.Duration((1 - a) * 365 * 24 * float64(time.Hour))
}

func dur(d time.Duration) string {
	d = d.Round(time.Second)
	return fmt.Sprintf("%dh%02dm%02ds", int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60)
}

func main() {
	fmt.Println("== 1. N+M 集群可用性（单台 99%）==")
	for _, n := range []int{3, 5, 10, 20} {
		for _, m := range []int{0, 1, 2} {
			a := clusterAvail(n, m, 0.99)
			fmt.Printf("%2d 台 N+%d → %10.6f%% 年停机 %s\n", n, m, a*100, dur(yearDown(a)))
		}
	}

	fmt.Println("\n== 2. 故障转移后的过载（坏 1 台）==")
	for _, n := range []int{3, 5, 10} {
		for _, u := range []float64{0.5, 0.7, 0.9} {
			o := overload(u, n, 1)
			verdict := "可接管"
			switch {
			case o > 1.000001:
				verdict = "被打满→雪崩"
			case math.Abs(o-1) < 0.0001:
				verdict = "正好卡在100%，抖动即挂"
			case o >= 0.9:
				verdict = "可接管但没余量"
			}
			fmt.Printf("%2d 台 基线 %2.0f%% → 坏 1 台后 %3.0f%% %s\n", n, u*100, o*100, verdict)
		}
	}

	fmt.Println("\n== 3. 接管后留 15% 余量，基线最高能到多少 ==")
	for _, n := range []int{2, 3, 5, 10, 20} {
		fmt.Printf("%2d 台 → 基线上限 %.1f%%（坏 1 台后 %.1f%%）\n",
			n, 0.85*float64(n-1)/float64(n)*100, 0.85*100)
	}

	fmt.Println("\n== 4. 主备 / 双活 / 三单元（年故障 4 次，检测固定 120s）==")
	type form struct {
		name    string
		units   int
		base    float64
		switchS int
	}
	// sw 是单次切换秒数：主备人工切换 30 分钟，双活/三单元 10 秒。
	// 三单元各承担 1/3，坏一个后剩 2/3 容量，所以基线取 2/3 时接管后正好 100%。
	for _, f := range []form{
		{"主备", 2, 0.50, 30 * 60},
		{"双活", 2, 0.50, 10},
		{"三单元互备", 3, 2.0 / 3, 10},
	} {
		down := time.Duration(4*(120+f.switchS)) * time.Second
		a := 1 - down.Hours()/(365*24)
		fmt.Printf("%-6s 单元 %d 基线 %3.0f%% 故障后 %3.0f%% 年停机 %8s 可用性 %.5f%%\n",
			f.name, f.units, f.base*100, overload(f.base, f.units, 1)*100, dur(down), a*100)
	}

	fmt.Println("\n== 5. LWW 在时钟偏差下丢掉后写 ==")
	type write struct {
		value string
		ts    int64 // 发送方本地时钟（秒）
	}
	lww := func(a, b write) write {
		if a.ts >= b.ts {
			return a
		}
		return b
	}
	// B 的时钟准：10:00:01 写入 100。
	// A 的时钟慢 2 秒：真实 10:00:02 写入 99，却只盖上 10:00:00 的时间戳。
	b := write{"100", 1_750_000_001}
	a := write{"99", 1_750_000_000}
	win := lww(a, b)
	fmt.Printf("A: 值=%s 时间戳=%d（真实更晚，但时钟慢 2s）\n", a.value, a.ts)
	fmt.Printf("B: 值=%s 时间戳=%d\n", b.value, b.ts)
	fmt.Printf("LWW 合并结果=%s；真实最后写入是 A 的 %s → 丢了一次更新\n", win.value, a.value)
}
