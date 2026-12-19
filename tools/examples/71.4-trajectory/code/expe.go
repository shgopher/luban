package main

import "fmt"

// expE：同一个编码器，量化精度从 1e-6 放到 1e-7，字节花在哪里？
// 回答「实测 A 的 ③ 是 4.38 B/点，生产 blob 却是 4.96 B/点」这个差。
func expE() {
	const n = 1_000_000
	pts := genTrajectory(n, 42, baseLng, baseLat, 6000, 3)
	fmt.Printf("E points=%d seed=42 box=6km noise_sigma=3m sample=1-5s\n", n)
	fmt.Printf("%-8s %-9s %-11s %-28s %-28s %s\n", "scale", "B/点", "总字节",
		"ts 长度分布 1-5B", "lng 长度分布 1-5B", "lat 长度分布 1-5B")
	for _, scale := range []float64{1e6, 1e7} {
		var total int
		var tsH, lngH, latH [10]int
		var pTS, pLng, pLat int64
		for i, p := range pts {
			lngQ, latQ := int64(p.Lng*scale), int64(p.Lat*scale)
			var dTS, dLng, dLat uint64
			if i == 0 {
				dTS, dLng, dLat = uint64(p.TS), zigzag(lngQ), zigzag(latQ)
			} else {
				dTS, dLng, dLat = uint64(p.TS-pTS), zigzag(lngQ-pLng), zigzag(latQ-pLat)
			}
			a, b, c := uvarintLen(dTS), uvarintLen(dLng), uvarintLen(dLat)
			tsH[a]++
			lngH[b]++
			latH[c]++
			total += a + b + c
			pTS, pLng, pLat = p.TS, lngQ, latQ
		}
		pct := func(h [10]int) string {
			return fmt.Sprintf("%.1f%%/%.1f%%/%.1f%%/%.1f%%/%.1f%%",
				100*float64(h[1])/n, 100*float64(h[2])/n, 100*float64(h[3])/n,
				100*float64(h[4])/n, 100*float64(h[5])/n)
		}
		fmt.Printf("%-8.0e %-9.2f %-11d %-28s %-28s %s\n",
			scale, float64(total)/n, total, pct(tsH), pct(lngH), pct(latH))
	}
}