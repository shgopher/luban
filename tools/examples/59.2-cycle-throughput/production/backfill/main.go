// backfill.go —— 把 events.csv 转成 OpenMetrics 文本，供 promtool 回填到 TSDB。
package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"os"
	"strconv"
	"time"
)

type item struct{ arrive, start, done float64 } // 单位：天

const days = 95 // 回填 0..95 天，覆盖 12 周到达 + 排空

var fineBuckets = func() []float64 {
	b := make([]float64, 0, 57)
	for h := 6; h <= 336; h += 6 {
		b = append(b, float64(h)*3600)
	}
	return append(b, plusInf())
}()

var coarseBuckets = []float64{24 * 3600, 72 * 3600, 168 * 3600, 336 * 3600, plusInf()}

func plusInf() float64 { return 1e18 }

func load(path string) []item {
	f, err := os.Open(path)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		panic(err)
	}
	var out []item
	for i, r := range rows[1:] {
		if len(r) != 3 {
			fmt.Fprintf(os.Stderr, "第 %d 行不是 3 列\n", i+2)
			os.Exit(2)
		}
		parse := func(s string) float64 {
			v, err := strconv.ParseFloat(s, 64)
			if err != nil {
				fmt.Fprintf(os.Stderr, "第 %d 行无法解析为数字：%q\n", i+2, s)
				os.Exit(2)
			}
			return v
		}
		out = append(out, item{parse(r[0]), parse(r[1]), parse(r[2])})
	}
	return out
}

func leLabel(b float64) string {
	if b >= 1e18 {
		return "+Inf"
	}
	return strconv.FormatInt(int64(b), 10)
}

// hist 输出某一天截止的累计直方图（只统计 items 中 done <= d 的工单）。
func hist(name string, items []item, d float64, tsSec int64, buckets []float64, w *os.File) {
	vals := make([]float64, 0, len(items))
	for _, it := range items {
		if it.done <= d {
			vals = append(vals, (it.done-it.arrive)*86400)
		}
	}
	sum := 0.0
	for _, v := range vals {
		sum += v
	}
	for _, b := range buckets {
		c := 0
		for _, v := range vals {
			if v <= b {
				c++
			}
		}
		fmt.Fprintf(w, "%s_bucket{le=\"%s\"} %d %d\n", name, leLabel(b), c, tsSec)
	}
	fmt.Fprintf(w, "%s_sum %g %d\n", name, sum, tsSec)
	fmt.Fprintf(w, "%s_count %d %d\n", name, len(vals), tsSec)
}

func main() {
	events := flag.String("events", "events.csv", "工单事件 CSV")
	end := flag.Int64("end", time.Now().Unix()-60, "第 95 天采样点对应的 Unix 秒（默认当前时间前 60 秒）")
	flag.Parse()
	items := load(*events)
	base := *end - int64(days)*86400

	// 1. 细桶直方图：6 小时一档到 336 小时。
	fmt.Println("# TYPE delivery_cycle_seconds histogram")
	for d := 0; d <= days; d++ {
		hist("delivery_cycle_seconds", items, float64(d), base+int64(d)*86400, fineBuckets, os.Stdout)
	}
	// 2. 粗桶直方图（失败路径用）：只有 24/72/168/336 小时四档。
	fmt.Println("# TYPE delivery_cycle_coarse_seconds histogram")
	for d := 0; d <= days; d++ {
		hist("delivery_cycle_coarse_seconds", items, float64(d), base+int64(d)*86400, coarseBuckets, os.Stdout)
	}
	// 3. 只统计 84 天内关闭的工单（失败路径用）。
	closed := make([]item, 0, len(items))
	for _, it := range items {
		if it.done <= 84 {
			closed = append(closed, it)
		}
	}
	fmt.Println("# TYPE delivery_cycle_closed_seconds histogram")
	for d := 0; d <= days; d++ {
		cut := float64(d)
		if cut > 84 {
			cut = 84
		}
		hist("delivery_cycle_closed_seconds", closed, cut, base+int64(d)*86400, fineBuckets, os.Stdout)
	}
	// 4. 每天结束时的在制品数量（gauge）与累计在制品秒数（counter）。
	fmt.Println("# TYPE delivery_wip gauge")
	for d := 0; d <= days; d++ {
		wip := 0
		for _, it := range items {
			if it.arrive <= float64(d) && float64(d) < it.done {
				wip++
			}
		}
		fmt.Printf("delivery_wip %d %d\n", wip, base+int64(d)*86400)
	}
	fmt.Println("# TYPE delivery_wip_seconds_total counter")
	for d := 0; d <= days; d++ {
		areaDays := 0.0
		for _, it := range items {
			lo := it.arrive
			if lo < 0 {
				lo = 0
			}
			hi := it.done
			if hi > float64(d) {
				hi = float64(d)
			}
			if hi > lo {
				areaDays += hi - lo
			}
		}
		fmt.Printf("delivery_wip_seconds_total %g %d\n", areaDays*86400, base+int64(d)*86400)
	}
	fmt.Println("# EOF")
}
