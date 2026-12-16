package main

import "fmt"

// 固定输入：一次 50 TB 的跨云迁移，年节省 12 万元。
// 体积按 1 TB = 1024 GB，网络带宽按 1 Gbps = 1000 Mbps = 125 MB/s。
func main() {
	const (
		tb              = 50.0
		gbPerTB         = 1024.0
		egressPrice     = 0.5    // 元 / GB
		gbps            = 1.0    // 有效带宽
		personMonthCNY  = 30000.0 // 元 / 人月
		laborPM         = 6.0    // 人月
		dualRunMonths   = 2.0    // 月
		steadyPerMonth  = 30000.0 // 元 / 月
		savingPerYear   = 120000.0 // 元 / 年
	)

	gb := tb * gbPerTB
	egress := gb * egressPrice
	mbPerSec := gbps * 1000.0 / 8.0
	days := gb*1000.0 / mbPerSec / 3600.0 / 24.0
	labor := laborPM * personMonthCNY
	dualRun := dualRunMonths * steadyPerMonth
	total := egress + labor + dualRun
	payback := total / savingPerYear

	fmt.Printf("egress_gb=%.0f\n", gb)
	fmt.Printf("egress_cny=%.0f\n", egress)
	fmt.Printf("transfer_days=%.2f\n", days)
	fmt.Printf("labor_cny=%.0f\n", labor)
	fmt.Printf("dualrun_cny=%.0f\n", dualRun)
	fmt.Printf("total_cny=%.0f\n", total)
	fmt.Printf("saving_cny_per_year=%.0f\n", savingPerYear)
	fmt.Printf("payback_years=%.2f\n", payback)
	if payback >= 2 {
		fmt.Println("decision=议价，不迁")
	} else {
		fmt.Println("decision=可以迁")
	}
}
