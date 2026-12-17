// flow_stats.go —— 12 周工单流的事件仿真，再算吞吐、时间加权 WIP 和周期分布。
package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"sort"
)

type item struct{ arrive, start, done float64 } // 单位：天

func main() {
	csvOut := flag.String("csv", "", "把工单事件写到 CSV（arrive,start,done 单位：天）")
	flag.Parse()

	rng := rand.New(rand.NewSource(17))
	const (
		days          = 84.0 // 12 周
		slots         = 6    // 6 个并行开发位
		medianService = 2.2  // 单件服务时长中位数（天）
	)

	// 1. 生成到达时刻：前 6 周 1.6 件/天，后 6 周 2.3 件/天（泊松到达）。
	var arrivals []float64
	for t := 0.0; ; {
		rate := 1.6
		if t >= days/2 {
			rate = 2.3
		}
		t += rng.ExpFloat64() / rate
		if t >= days {
			break
		}
		arrivals = append(arrivals, t)
	}

	// 2. 逐个工单排进最早空闲的开发位；服务时长服从对数正态（中位 2.2 天）。
	freeAt := make([]float64, slots)
	items := make([]item, 0, len(arrivals))
	for _, a := range arrivals {
		s := 0
		for j := 1; j < slots; j++ {
			if freeAt[j] < freeAt[s] {
				s = j
			}
		}
		start := math.Max(a, freeAt[s])
		done := start + math.Exp(math.Log(medianService)+0.55*rng.NormFloat64())
		freeAt[s] = done
		items = append(items, item{a, start, done})
	}

	// 3. 统计：吞吐、时间加权 WIP、周期分位与等待占比。
	n := len(items)
	if *csvOut != "" {
		writeCSV(*csvOut, items)
	}
	var cycle, wait []float64
	t0, t1 := items[0].arrive, 0.0
	for _, it := range items {
		cycle = append(cycle, (it.done-it.arrive)*24)
		wait = append(wait, (it.start-it.arrive)*24)
		if it.arrive < t0 {
			t0 = it.arrive
		}
		if it.done > t1 {
			t1 = it.done
		}
	}
	avgWIP := timeWeightedWIP(items, 0, 95) // 整 95 天窗口：含 12 周到达 + 排空，两头空窗没有在制品
	throughput := float64(n) / (days / 7)
	lamT := float64(n) / (95.0 / 7)
	mean := sum(cycle) / float64(n)
	overMean := 0
	for _, c := range cycle {
		if c > mean {
			overMean++
		}
	}

	fmt.Printf("12 周完成 %d 件；吞吐 λ = %.2f 件/周\n", n, throughput)
	fmt.Printf("时间加权平均在制品 L = %.2f 件\n", avgWIP)
	fmt.Println("交付周期（小时）：")
	for _, p := range []float64{0.5, 0.85, 0.95} {
		fmt.Printf("  P%-3.0f %6.1f   约 %4.1f 天\n", p*100, pct(cycle, p), pct(cycle, p)/24)
	}
	fmt.Printf("  均值 %6.1f   约 %4.1f 天；最长 %.1f 小时\n", mean, mean/24, maxOf(cycle))
	fmt.Printf("  超过均值的工单 %.0f%%\n", 100*float64(overMean)/float64(n))
	fmt.Printf("  排队等待占周期 %.0f%%；中位等待 %.1f 小时\n",
		100*sum(wait)/sum(cycle), median(wait))
	fmt.Printf("窗口：首件到达到最后一件完成 = %.1f 天；按整 95 天同窗口统计\n", t1-t0)
	correct := avgWIP / lamT * 7 * 24
	wrong := avgWIP / throughput * 7 * 24
	fmt.Printf("利特尔法则（同窗口）：L/λ_T = %.2f/%.2f = %.1f 小时，实测均值 %.1f 小时\n",
		avgWIP, lamT, correct, mean)
	fmt.Printf("若错用 84 天窗口：%.1f 小时 —— 与实测差 %.0f%%，是窗口不一致，不是法则失效\n",
		wrong, (wrong/mean-1)*100)
	fmt.Printf("若吞吐不变、在制品减半：W ≈ %.1f 小时（%.1f 天）\n", correct/2, correct/48)
}

// timeWeightedWIP 把每段相邻事件之间的在制品数乘以时长，再除以窗口长度。
func timeWeightedWIP(items []item, t0, t1 float64) float64 {
	var pts []float64
	for _, it := range items {
		pts = append(pts, it.arrive, it.done)
	}
	sort.Float64s(pts)
	uniq := pts[:1]
	for _, p := range pts[1:] {
		if p != uniq[len(uniq)-1] {
			uniq = append(uniq, p)
		}
	}
	area := 0.0
	for i := 0; i+1 < len(uniq); i++ {
		mid := (uniq[i] + uniq[i+1]) / 2
		c := 0
		for _, it := range items {
			if it.arrive <= mid && mid < it.done {
				c++
			}
		}
		area += float64(c) * (uniq[i+1] - uniq[i])
	}
	return area / (t1 - t0)
}

func pct(xs []float64, p float64) float64 {
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	k := float64(len(s)-1) * p
	lo := int(k)
	hi := int(math.Min(float64(lo+1), float64(len(s)-1)))
	return s[lo] + (s[hi]-s[lo])*(k-float64(lo))
}

func median(xs []float64) float64 { return pct(xs, 0.5) }

func sum(xs []float64) float64 {
	t := 0.0
	for _, x := range xs {
		t += x
	}
	return t
}

func maxOf(xs []float64) float64 {
	m := xs[0]
	for _, x := range xs {
		if x > m {
			m = x
		}
	}
	return m
}

func writeCSV(path string, items []item) {
	f, err := os.Create(path)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	w := csv.NewWriter(f)
	w.Write([]string{"arrive_days", "start_days", "done_days"})
	for _, it := range items {
		w.Write([]string{fmt.Sprintf("%.6f", it.arrive), fmt.Sprintf("%.6f", it.start), fmt.Sprintf("%.6f", it.done)})
	}
	w.Flush()
	if err := w.Error(); err != nil {
		panic(err)
	}
}
