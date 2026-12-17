package main

import (
	"encoding/csv"
	"fmt"
	"os"
	"slices"
	"sort"
	"time"
)

// 口径写死：迁入这四个状态算增值，其余（就绪/待评审/待测试/待发布…）算等待。
var vatStates = map[string]bool{"分析": true, "开发中": true, "评审中": true, "测试中": true}

type event struct {
	ts       time.Time
	from, to string
}

func pct(xs []float64, p float64) float64 { // 线性插值百分位，与 SQL 的 percentile_cont 同口径
	sort.Float64s(xs)
	k := float64(len(xs)-1) * p
	lo, hi := int(k), min(int(k)+1, len(xs)-1)
	return xs[lo] + (xs[hi]-xs[lo])*(k-float64(lo))
}

func main() {
	f, _ := os.Open(os.Args[1])
	rows, _ := csv.NewReader(f).ReadAll()
	ev := map[string][]event{}
	for _, r := range rows[1:] {
		t, _ := time.Parse(time.RFC3339, r[1])
		ev[r[0]] = append(ev[r[0]], event{t, r[2], r[3]})
	}
	lts, tv, tl, rework := []float64{}, 0.0, 0.0, 0
	for _, es := range ev {
		sort.Slice(es, func(i, j int) bool { return es[i].ts.Before(es[j].ts) })
		var vat float64
		for i := 0; i+1 < len(es); i++ {
			if vatStates[es[i].to] { // 按「迁入状态」归类这段等待/加工
				vat += es[i+1].ts.Sub(es[i].ts).Hours()
			}
			if es[i].from == "测试中" && es[i].to == "开发中" {
				rework++
			}
		}
		lt := es[len(es)-1].ts.Sub(es[0].ts).Hours()
		lts = append(lts, lt/24)
		tv, tl = tv+vat, tl+lt
	}
	fe := tv / tl
	fmt.Printf("需求 %d 个；前置时间（天）：P50 %.1f  P85 %.1f  均值 %.1f  最长 %.1f\n",
		len(lts), pct(lts, .5), pct(lts, .85), tl/24/float64(len(lts)), slices.Max(lts))
	fmt.Printf("汇总：增值 %.0fh，等待 %.0fh，合计 %.0fh（%.1f 天）\n", tv, tl-tv, tl, tl/24)
	fmt.Printf("流动效率 = 增值 / 总时长 = %.1f%%；等待占 %.1f%%\n", fe*100, (1-fe)*100)
	fmt.Printf("%%C/A（被打回比例）= %d/%d = %.0f%%\n", rework, len(lts), 100*float64(rework)/float64(len(lts)))
}
