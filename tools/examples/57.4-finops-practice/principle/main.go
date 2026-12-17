// 原理版：一张月度账单 → 单位成本，以及三把刀按顺序作用后的真实节省。
// 只依赖标准库：GO111MODULE=off go run main.go
package main

import "fmt"

type billItem struct {
	name   string
	amount float64 // 月成本（元）
}

func main() {
	bill := []billItem{
		{"计算（EC2/K8s）", 120_000},
		{"存储", 60_000},
		{"数据库", 40_000},
		{"网络/CDN", 30_000},
		{"可观测性", 20_000},
	}
	total := 0.0
	for _, b := range bill {
		total += b.amount
	}
	const orders = 500_000.0
	fmt.Printf("月成本 %.0f 元，月订单 %.0f → 单位成本 %.3f 元/单\n\n", total, orders, total/orders)

	// 三把刀作用在“同一笔计算费”上：每一步都拿上一步剩下的基数算，不能拿原始 120000 各算各的
	compute := 120_000.0
	cuts := []struct {
		name  string
		ratio float64
	}{
		{"rightsizing（降配）", 0.30},
		{"承诺折扣（RI/SP）", 0.40},
		{"闲置回收", 0.05},
	}
	saving := 0.0
	for _, c := range cuts {
		before := compute
		s := before * c.ratio
		compute -= s
		saving += s
		fmt.Printf("%-22s 基数 %9.0f → 省 %8.0f → 剩 %8.0f\n", c.name, before, s, compute)
	}

	// 另两把刀作用在各自的项目上
	storageSaving := 60_000.0 * 0.50
	obsSaving := 20_000.0 * 0.40
	saving += storageSaving + obsSaving
	fmt.Printf("%-22s 基数 %9.0f → 省 %8.0f → 剩 %8.0f\n", "存储分层", 60_000.0, storageSaving, 60_000.0-storageSaving)
	fmt.Printf("%-22s 基数 %9.0f → 省 %8.0f → 剩 %8.0f\n\n", "日志采样与保留期", 20_000.0, obsSaving, 20_000.0-obsSaving)

	// 错误做法：把计算费的三项比例直接相加，再各自乘原始基数
	naive := 120_000.0*(0.30+0.40+0.05) + storageSaving + obsSaving
	fmt.Printf("按顺序作用（正确）：省 %.0f 元（%.1f%%），优化后单位成本 %.3f 元/单\n",
		saving, saving/total*100, (total-saving)/orders)
	fmt.Printf("把比例直接相加（错误）：省 %.0f 元（%.1f%%）—— 高估了 %.0f 元\n",
		naive, naive/total*100, naive-saving)
}