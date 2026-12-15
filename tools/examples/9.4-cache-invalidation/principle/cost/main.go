package main

import "fmt"

func main() {
	const (
		urls       = 10_000
		perReq     = 500
		qps        = 1
		sizeMB     = 2.0
		preheatMbs = 100.0
	)
	reqs := (urls + perReq - 1) / perReq
	seconds := float64(reqs) / qps
	gb := float64(urls) * sizeMB / 1024
	preheatS := gb * 8 * 1024 / preheatMbs
	fmt.Printf("对象 %d 个，批量 %d/次 → %d 次刷新请求，按 %d QPS 需 %.0fs\n", urls, perReq, reqs, qps, seconds)
	fmt.Printf("预热总量 %.1f GB，按 %.0f Mbps 回源需 %.0fs（约 %.1f 分钟）\n", gb, preheatMbs, preheatS, preheatS/60)
}
