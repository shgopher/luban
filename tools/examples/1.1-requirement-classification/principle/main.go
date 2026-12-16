package main

import (
	"fmt"
	"math"
	"sort"
)

type Item struct {
	ID, Kind, Text, Metric, Target, Load, Window, Method, Owner string
	Negotiable                                                  bool
}

func avg(xs []float64) float64 {
	sum := 0.0
	for _, x := range xs {
		sum += x
	}
	return sum / float64(len(xs))
}

func p99(xs []float64) float64 {
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	rank := int(math.Ceil(0.99 * float64(len(s)))) // 最近秩：第 ceil(0.99*n) 个
	return s[rank-1]
}

func nfrReady(i Item) bool {
	return i.Metric != "" && i.Target != "" && i.Load != "" &&
		i.Window != "" && i.Method != "" && i.Owner != ""
}

func main() {
	fr := Item{ID: "FR-001", Kind: "功能性需求", Text: "超过 30 分钟未支付 → 订单已取消并释放库存"}
	fmt.Printf("FR: %s | %s\n", fr.ID, fr.Text)

	nfr := Item{ID: "NFR-PERF-001", Kind: "非功能性需求",
		Metric: "http_server_request_duration_seconds", Target: "p99<=200ms",
		Load: "100 并发", Window: "5m 滑动窗口", Method: "k6 压测", Owner: "交易域"}
	fmt.Printf("NFR 可验收=%v | %s | %s @ %s\n", nfrReady(nfr), nfr.Metric, nfr.Target, nfr.Load)

	c := Item{ID: "CON-001", Kind: "约束", Text: "订单数据不出境", Negotiable: false}
	fmt.Printf("CONSTRAINT: %s | negotiable=%v\n", c.Text, c.Negotiable)

	xs := []float64{5, 6, 7, 8, 9, 10, 11, 12, 13, 400}
	rank := int(math.Ceil(0.99 * float64(len(xs))))
	fmt.Printf("n=%d 平均=%.1fms P99(rank=%d)=%.0fms 判定=%v\n",
		len(xs), avg(xs), rank, p99(xs), p99(xs) <= 200)
}
