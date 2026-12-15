package main

import "fmt"

// sample 是一次采样：name 是场景标签，free 是该 zone 的剩余页数。
type sample struct {
	name string
	free int
}

func main() {
	// min 直接抄自归档的 /proc/zoneinfo，不让程序自己猜内核按 zone 拆分 min_free_kbytes 的权重。
	const minPages = 6336
	low := minPages * 5 / 4  // 内核固定算式：low = min * 5 / 4
	high := minPages * 3 / 2 // 内核固定算式：high = min * 3 / 2
	fmt.Printf("min=%d low=%d high=%d\n", minPages, low, high)

	samples := []sample{
		{"充足", 12000},
		{"偏高", 8000},
		{"偏低", 7000},
		{"危险", 5000},
	}
	for _, s := range samples {
		path := "fast"
		switch {
		case s.free < minPages:
			path = "direct reclaim"
		case s.free < low:
			path = "kswapd"
		}
		fmt.Printf("%s free=%5d -> %s\n", s.name, s.free, path)
	}

	// 回收账：扫 1200 页，真正收回 900 页；差 300 页是扫了却回收不动的页。
	scanned, stolen := 1200, 900
	freeAfter := minPages + stolen
	fmt.Printf("scan=%d steal=%d ratio=%d%%\n", scanned, stolen, stolen*100/scanned)
	fmt.Printf("free_after=%d (<low=%d -> kswapd continues)\n", freeAfter, low)
}
