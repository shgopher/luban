package main

import "fmt"

// 单价是「示例量级」，用于演示成本结构，不是任何厂商的报价。
type tier struct {
	name      string
	gbPrice   float64 // 美元 / GB / 月
	getPer1k  float64 // 美元 / 千次 GET
	retrieval float64 // 美元 / GB 取回（含解冻）
	minDays   int     // 最短存储期，提前删除要补差价
}

type usage struct {
	tier
	gb        float64
	gets      float64
	retrieveG float64
}

func main() {
	tiers := map[string]tier{
		"hot":     {"热", 0.0230, 0.0004, 0.000, 0},
		"warm":    {"温", 0.0125, 0.0010, 0.010, 30},
		"cold":    {"冷", 0.0040, 0.0100, 0.030, 90},
		"archive": {"归档", 0.0010, 0.0500, 0.120, 180},
	}

	totalGB := 102400.0 // 100 TB
	plan := []usage{
		{tiers["hot"], totalGB * 0.10, 50e6, 0},
		{tiers["warm"], totalGB * 0.20, 5e6, 2048},
		{tiers["cold"], totalGB * 0.40, 200e3, 2048},
		{tiers["archive"], totalGB * 0.30, 1e3, 512},
	}

	fmt.Printf("%-6s %9s %10s %10s %10s %10s\n", "层", "容量GB", "存储费", "请求费", "取回费", "小计")
	var tiered float64
	for _, u := range plan {
		storage := u.gb * u.gbPrice
		req := u.gets / 1000 * u.getPer1k
		ret := u.retrieveG * u.retrieval
		sum := storage + req + ret
		tiered += sum
		fmt.Printf("%-6s %9.0f %10.2f %10.2f %10.2f %10.2f\n", u.name, u.gb, storage, req, ret, sum)
	}

	allHot := totalGB*tiers["hot"].gbPrice + 55.2e6/1000*tiers["hot"].getPer1k
	fmt.Printf("\n全部放热层：$%.2f/月；分层后：$%.2f/月；节省 %.0f%%\n",
		allHot, tiered, (1-tiered/allHot)*100)

	// 误把所有数据扔进归档，但每月要回读 30 TB
	allArchiveStorage := totalGB * tiers["archive"].gbPrice
	rehydrate := 30720.0 * tiers["archive"].retrieval
	fmt.Printf("全部归档 + 每月回读 30TB：$%.2f（存储 %.2f + 取回 %.2f），比全热贵 %.1f 倍\n",
		allArchiveStorage+rehydrate, allArchiveStorage, rehydrate,
		(allArchiveStorage+rehydrate)/allHot)

	// 取回一次 1TB 的钱，够在归档层存多久
	for _, key := range []string{"cold", "archive"} {
		t := tiers[key]
		one := 1024 * t.retrieval
		year := 1024 * t.gbPrice * 12
		fmt.Printf("在%s层取回 1TB 要 $%.2f，相当于存 %.1f 个月（$%.2f/年）\n",
			t.name, one, one/(1024*t.gbPrice), year)
	}

	// 最短存储期罚金：10TB 归档存 30 天就删
	early := 10240.0 * tiers["archive"].gbPrice * float64(tiers["archive"].minDays-30) / 30
	fmt.Printf("10TB 归档只存 30 天就删：补缴剩余 150 天，罚金 $%.2f\n", early)
}
