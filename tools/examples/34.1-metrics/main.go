// 34.1 性能指标：平均值 / 分位数 / 利特尔法则 / 利用率，四段可复算的演示。
// 只用整数毫秒，便于手算对齐；真实系统用直方图桶累积（见 50.4 度量）。
package main

import (
	"fmt"
	"math"
	"sort"
)

// pct 用「最近秩」算分位数：把 n 个样本排好序，取第 ceil(p*n) 个（从 1 数起）。
// 任何分位数实现的第一步都是「排好序 + 找到那个位置」，直方图桶只是把这两步换成累积计数。
func pct(xs []int, p float64) int {
	s := append([]int(nil), xs...) // 不改动入参：调用方还要用它算平均
	sort.Ints(s)
	// math.Ceil 取「向上取整」：p=0.99、n=1000 时 ceil(990)=990，取第 990 个样本。
	idx := int(math.Ceil(p*float64(len(s)))) - 1 // 转成 0 起下标
	if idx < 0 {
		idx = 0
	}
	if idx >= len(s) {
		idx = len(s) - 1
	}
	return s[idx]
}

func avg(xs []int) float64 {
	sum := 0
	for _, v := range xs {
		sum += v
	}
	return float64(sum) / float64(len(xs))
}

func repeat(v, n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = v
	}
	return out
}

func main() {
	// ① 97 个 20ms + 3 个 500ms：平均值 34.4ms，P99 却是 500ms。
	one := append(repeat(20, 97), repeat(500, 3)...)
	fmt.Printf("① n=%d avg=%.2fms p50=%dms p95=%dms p99=%dms max=%dms\n",
		len(one), avg(one), pct(one, 0.50), pct(one, 0.95), pct(one, 0.99), pct(one, 1.0))

	// ② 两台机器：A 流量大且快，B 流量小但慢；P99 不能求平均。
	a := append(repeat(20, 990), repeat(500, 10)...)
	b := append(repeat(20, 9), repeat(500, 1)...)
	all := append(append([]int(nil), a...), b...)
	fmt.Printf("② A n=%d avg=%.2fms p99=%dms\n", len(a), avg(a), pct(a, 0.99))
	fmt.Printf("② B n=%d avg=%.2fms p99=%dms\n", len(b), avg(b), pct(b, 0.99))
	fmt.Printf("② 两台 P99 取平均 = %dms   ← 错，这个数谁都不是\n", (pct(a, 0.99)+pct(b, 0.99))/2)
	fmt.Printf("② 合并样本再算 P99 = %dms   ← 对\n", pct(all, 0.99))
	fmt.Printf("② 全局 avg=%.2fms 全局 p99=%dms\n", avg(all), pct(all, 0.99))

	// ③ 利特尔法则反解吞吐上限：连接池 10 个，每请求占 50ms。
	concurrency, serviceMs := 10.0, 50.0
	fmt.Printf("③ L=%.0f W=%.0fms → 吞吐上限 = %.0f QPS\n",
		concurrency, serviceMs, concurrency/(serviceMs/1000))
	fmt.Printf("③ 想扛 400 QPS：连接加到 %.0f 个，或把 W 降到 %.0fms\n",
		400*serviceMs/1000, 1000*concurrency/400)

	// ④ M/M/1 的排队放大：W = Ws/(1-ρ)，L = ρ/(1-ρ)。
	//    它不是定理级的预测，只说明「越接近满负荷，排队越不成比例」。
	fmt.Println("④  ρ    系统内请求数L  响应时间倍数")
	for _, rho := range []float64{0.5, 0.7, 0.8, 0.9, 0.95, 0.98} {
		fmt.Printf("   %.2f   %8.1f      %6.1f×\n", rho, rho/(1-rho), 1/(1-rho))
	}
}
