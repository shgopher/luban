package main

import (
	"fmt"
	"time"
)

// series 计算串联可用性：任何一环挂，整体就挂。
func series(as ...float64) float64 {
	p := 1.0
	for _, a := range as {
		p *= a
	}
	return p
}

// parallel 计算并联可用性：全部挂才挂，前提是故障相互独立。
func parallel(as ...float64) float64 {
	q := 1.0
	for _, a := range as {
		q *= 1 - a
	}
	return 1 - q
}

// yearDown 把可用性换算成一年的停机时长；一年按 365 天 = 8760 小时算。
func yearDown(a float64) time.Duration {
	return time.Duration((1 - a) * 365 * 24 * float64(time.Hour))
}

func dur(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	d = d.Round(time.Second)
	return fmt.Sprintf("%dh%02dm%02ds", int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60)
}

func makeN(n int, a float64) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = a
	}
	return out
}

func main() {
	fmt.Println("== 1. 单个 9 的换算（一年按 365 天）==")
	for _, a := range []float64{0.99, 0.999, 0.9995, 0.9999, 0.99999} {
		d := yearDown(a)
		// 年故障 12 次 ≈ 每月 1 次，所以单次上限 = 年预算 / 12。
		fmt.Printf("%8.3f%% 年停机 %13s 月停机 %11s 日停机 %9s 单次上限(年12次) %11s\n",
			a*100, dur(d), dur(d/12), dur(d/365), dur(d/12))
	}

	fmt.Println("\n== 2. 串联：依赖越多越不可用（每个 99.99%）==")
	for _, n := range []int{2, 5, 10, 20, 50} {
		a := series(makeN(n, 0.9999)...)
		fmt.Printf("%2d 个串联 → %12.6f%% 年停机 %s\n", n, a*100, dur(yearDown(a)))
	}

	fmt.Println("\n== 3. 并联：冗余的收益（每个 99%，故障独立）==")
	for _, n := range []int{1, 2, 3, 4} {
		a := parallel(makeN(n, 0.99)...)
		fmt.Printf("%d 个并联 → %14.10f%% 年停机 %s\n", n, a*100, dur(yearDown(a)))
	}

	fmt.Println("\n== 4. 混合：串联里的单点是天花板 ==")
	lb := 0.9999                         // 负载均衡只有 1 台
	app := parallel(0.999, 0.999, 0.999) // 应用 3 副本，每个 99.9%
	db := parallel(0.999, 0.999)         // 数据库 2 副本，每个 99.9%
	total := series(lb, app, db)
	fmt.Printf("LB(1 台 99.99%%) + App(3 副本) + DB(2 副本)\n")
	fmt.Printf("  App 并联 %.9f%%  DB 并联 %.9f%%\n", app*100, db*100)
	fmt.Printf("  整体 %.6f%% 年停机 %s\n", total*100, dur(yearDown(total)))
	total2 := series(parallel(lb, lb), app, db)
	fmt.Printf("  LB 改 2 台并联后：%.6f%% 年停机 %s\n", total2*100, dur(yearDown(total2)))

	fmt.Println("\n== 5. 从 9 反推 MTTR 预算 ==")
	for _, a := range []float64{0.999, 0.9999} {
		for _, f := range []int{1, 4, 12} {
			fmt.Printf("SLO %.4f 且年故障 %2d 次 → 单次 MTTR 上限 %s\n",
				a, f, dur(yearDown(a)/time.Duration(f)))
		}
	}

	fmt.Println("\n== 6. 独立性假设一破，并联就失效 ==")
	// q 是单副本的不可用概率；rho 是“两个副本一起挂”占单副本故障的比例。
	// 这是简化模型：rho=0 时两副本独立，rho=1 时完全同生共死。
	for _, rho := range []float64{0, 0.5, 0.9, 0.99, 1.0} {
		q := 1 - 0.99
		bothFail := (1-rho)*q*q + rho*q
		a := 1 - bothFail
		fmt.Printf("rho=%.2f → 双副本整体 %.6f%% 年停机 %s\n", rho, a*100, dur(yearDown(a)))
	}
}
