// 74.5 原理版：只用 Go 标准库，跑出「频控边际 CPA」与「holdout 增量」两张账。
// 跑法：go run main.go   （不依赖数据库、不依赖任何外部组件）
package main

import (
	"fmt"
	"math"
)

// lcg：线性同余伪随机数生成器。同一个种子每次跑出同一串数，
// 所以下文所有数字都可以用 go run main.go 原样复现。
func lcg(seed uint64) func() float64 {
	x := seed
	return func() float64 {
		x = x*6364136223846793005 + 1442695040888963407
		return float64(x>>11) / float64(1<<53)
	}
}

type result struct {
	name                string
	imp, reach          int
	clicks, conv        int
	spend               float64
	cpa                 float64
	incConv, incPer100k float64
	ciLow               float64
}

// runCap：在 100 万用户、7 天里模拟「每用户最多看 capK 次」。
// capK=0 表示不限；10% 用户作为 holdout 对照组，一条广告都不投。
func runCap(capK int, ctr []float64) result {
	const users, days = 1_000_000, 7
	const cpm, budget, targetProb, baseConv, adCVR = 10.0, 20000.0, 0.30, 0.005, 0.08

	r := lcg(7405)
	expo := make([]int, users)
	ctrl := make([]bool, users)
	for u := 0; u < users; u++ {
		ctrl[u] = u%10 == 0 // 每 10 个用户抽 1 个进对照组
	}
	var imp, reach, clicks, conv int
	spend := 0.0
	for d := 0; d < days; d++ {
		for u := 0; u < users; u++ {
			if ctrl[u] || r() >= targetProb {
				continue // 对照组不投；70% 的用户今天没被命中
			}
			limit := capK
			if capK == 0 {
				limit = days
			}
			if expo[u] >= limit || spend+cpm/1000.0 > budget+1e-9 {
				continue // 频控到顶或预算花完，都不再曝光
			}
			expo[u]++
			imp++
			if expo[u] == 1 {
				reach++ // 第一次曝光才算「触达了一个新的人」
			}
			spend += cpm / 1000.0
			j := expo[u] - 1 // 第 j+1 次曝光查表拿 CTR
			if j >= len(ctr) {
				j = len(ctr) - 1
			}
			if r() < ctr[j] {
				clicks++
				if r() < adCVR {
					conv++
				}
			}
		}
	}

	// 自然转化：对照组与实验组同分布（都是 0.5%），两组之差就是广告多带来的。
	r2 := lcg(99)
	ctrlN, ctrlConv, treatN, treatConv := 0, 0, 0, 0
	for u := 0; u < users; u++ {
		organic := 0
		if r2() < baseConv {
			organic = 1
		}
		if ctrl[u] {
			ctrlN++
			ctrlConv += organic
		} else {
			treatN++
			treatConv += organic
		}
	}
	treatConv += conv
	pT, pC := float64(treatConv)/float64(treatN), float64(ctrlConv)/float64(ctrlN)
	inc := pT - pC
	// 两组比例差的标准误，1.96 对应 95% 置信区间的下界（正态近似）。
	se := math.Sqrt(pT*(1-pT)/float64(treatN) + pC*(1-pC)/float64(ctrlN))
	name := fmt.Sprintf("%d", capK)
	if capK == 0 {
		name = "不限"
	}
	return result{name, imp, reach, clicks, conv, spend, spend / float64(conv),
		inc, inc * 100000, (inc - 1.96*se) * 100000}
}

func main() {
	ctr := []float64{0.030, 0.015, 0.008, 0.004, 0.002, 0.001, 0.0005}
	fmt.Println("=== 74.5 频控 1/2/3/不限：7 天、100 万用户、预算 2 万元、CPM 10 元 ===")
	fmt.Printf("%-6s %10s %10s %8s %8s %10s %8s\n", "上限", "曝光", "独立触达", "点击", "转化", "花费", "CPA")
	var res []result
	for _, capK := range []int{1, 2, 3, 0} {
		rr := runCap(capK, ctr)
		res = append(res, rr)
		fmt.Printf("%-6s %10d %10d %8d %8d %10.2f %8.2f\n",
			rr.name, rr.imp, rr.reach, rr.clicks, rr.conv, rr.spend, rr.cpa)
	}

	fmt.Println("\n=== 边际账：放宽一档，多曝光多少次、多花多少钱、多换多少转化 ===")
	fmt.Printf("%-12s %10s %8s %8s %10s %10s\n", "区间", "增量曝光", "增量点击", "增量转化", "增量花费", "边际 CPA")
	for i := 1; i < len(res); i++ {
		a, b := res[i-1], res[i]
		dConv := b.conv - a.conv
		fmt.Printf("%-12s %10d %8d %8d %10.2f %10.2f\n",
			a.name+"→"+b.name, b.imp-a.imp, b.clicks-a.clicks, dConv,
			b.spend-a.spend, (b.spend-a.spend)/float64(dConv))
	}

	fmt.Println("\n=== 增量实验：10% 对照（10 万）、90% 实验（90 万），95% 区间下限 ===")
	fmt.Printf("%-6s %10s %14s %12s %10s\n", "上限", "提升(pp)", "每 10 万人增量", "95% 下限", "结论")
	for _, rr := range res {
		verdict := "显著为正"
		if rr.ciLow <= 0 {
			verdict = "不显著"
		}
		fmt.Printf("%-6s %10.3f %14.0f %12.0f %10s\n",
			rr.name, rr.incConv*100, rr.incPer100k, rr.ciLow, verdict)
	}

	fmt.Println("\n=== 预算平滑：2 万元预算、CPM 10 元（当天总供给 300 万次曝光）===")
	weights := []float64{0.2, 0.2, 0.6, 1.0, 1.4, 1.6, 1.5, 1.4, 1.3, 1.2, 1.2, 1.3, 1.4, 1.3, 1.2, 1.2, 1.3, 1.5, 1.8, 2.0, 2.2, 2.0, 1.5, 1.0}
	sum := 0.0
	for _, w := range weights {
		sum += w
	}
	for _, mode := range []string{"尽快", "按流量比例"} {
		remaining, cum := 20000.0, make([]float64, len(weights))
		exhaust := 0
		for h, w := range weights {
			supplyCost := w / sum * 3_000_000 / 1000 * 10.0 // 这一小时全买下来要多少钱
			allow := remaining
			if mode == "按流量比例" {
				allow = 20000.0 * (w / sum) // 按这一小时流量占比分配到的预算
			}
			spend := math.Min(supplyCost, math.Min(allow, remaining))
			remaining -= spend
			cum[h] = 20000.0 - remaining
			if remaining <= 0.01 && exhaust == 0 {
				exhaust = h + 1
			}
		}
		fmt.Printf("%s：第 %2d 小时花完；6h 花 %5.0f 元，12h 花 %5.0f 元，24h 花 %5.0f 元\n",
			mode, exhaust, cum[5], cum[11], cum[23])
	}
}