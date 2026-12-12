package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
)

func die(format string, a ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", a...)
	os.Exit(2)
}

func readRows(path string) [][]string {
	f, err := os.Open(path)
	if err != nil {
		die("读取 %s 失败: %v", path, err)
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		die("解析 %s 失败: %v", path, err)
	}
	if len(rows) < 2 {
		die("%s 至少要有表头和一行数据", path)
	}
	return rows[1:]
}

func number(s, where string) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		die("%s 不是数字: %v", where, err)
	}
	return v
}

func main() {
	ledger := flag.String("ledger", "ledger.csv", "账本 CSV")
	metrics := flag.String("metrics", "metrics.csv", "业务指标 CSV")
	alloc := flag.String("alloc", "allocation.csv", "共享资源用量 CSV")
	denom := flag.String("denom", "orders", "单位成本的分母：orders 或 users")
	out := flag.String("out", "", "写报告到文件；留空只做 dry-run")
	flag.Parse()

	if *denom != "orders" && *denom != "users" {
		die("分母只能是 orders 或 users，收到 %s", *denom)
	}

	var infraFixed, infraStep, infraLinear, peopleFixed, shared float64
	for i, r := range readRows(*ledger) {
		if len(r) != 4 {
			die("账本第 %d 列数不对，要 4 列，收到 %d", i+2, len(r))
		}
		amount := number(r[3], fmt.Sprintf("账本第 %d 行 amount_cny", i+2))
		switch r[0] {
		case "infra":
			switch r[1] {
			case "fixed":
				infraFixed += amount
			case "step":
				infraStep += amount
			case "linear":
				infraLinear += amount
			default:
				die("账本第 %d 行 shape 只能是 fixed/step/linear，收到 %s", i+2, r[1])
			}
		case "people":
			peopleFixed += amount
		case "shared":
			shared += amount
		default:
			die("账本第 %d 行 scope 只能是 infra/people/shared，收到 %s", i+2, r[0])
		}
	}

	m := map[string]float64{}
	for i, r := range readRows(*metrics) {
		if len(r) != 2 {
			die("指标第 %d 列数不对，要 2 列，收到 %d", i+2, len(r))
		}
		m[strings.TrimSpace(r[0])] = number(r[1], fmt.Sprintf("指标第 %d 行 value", i+2))
	}
	keys := []string{"orders", "active_users", "price_cny", "pay_rate", "logistics_per_order",
		"service_per_order", "infra_linear_per_order", "step_size_orders", "step_price_cny",
		"monthly_fixed_salary", "cac_cny", "monthly_churn", "orders_per_user_month"}
	for _, k := range keys {
		if _, ok := m[k]; !ok {
			die("指标缺 %s", k)
		}
	}
	if m["orders"] <= 0 || m["active_users"] <= 0 || m["step_size_orders"] <= 0 || m["monthly_churn"] <= 0 {
		die("orders / active_users / step_size_orders / monthly_churn 必须大于 0")
	}

	infraTotal := infraFixed + infraStep + infraLinear
	d, dName := m["orders"], "orders"
	if *denom == "users" {
		d, dName = m["active_users"], "active_users"
	}
	linearPerOrder := m["infra_linear_per_order"]
	marginal := m["step_price_cny"]/m["step_size_orders"] + linearPerOrder
	varCost := m["price_cny"]*m["pay_rate"] + m["logistics_per_order"] + m["service_per_order"] + linearPerOrder
	margin := m["price_cny"] - varCost
	fixedAt := infraFixed + infraStep + m["monthly_fixed_salary"]
	monthMargin := margin * m["orders_per_user_month"]
	ltv := monthMargin / m["monthly_churn"]

	var b strings.Builder
	fmt.Fprintf(&b, "账本校验：infra %.0f + people %.0f + shared %.0f 元；分母 %s=%.0f\n",
		infraTotal, m["monthly_fixed_salary"], shared, dName, d)
	fmt.Fprintf(&b, "一、基础设施三桶：固定 %.0f 阶梯 %.0f 线性 %.0f → 合计 %.0f 元\n", infraFixed, infraStep, infraLinear, infraTotal)
	fmt.Fprintf(&b, "   单位成本 %.4f 元/%s；边际成本 %.4f 元/单（档单价/档容量 + 线性单价）\n", infraTotal/d, dName, marginal)
	if diff := infraLinear - m["orders"]*linearPerOrder; diff > 0.01 || diff < -0.01 {
		fmt.Fprintf(&b, "   注意：账本线性项与指标推算差 %.2f 元，先核对口径\n", diff)
	}
	fmt.Fprintf(&b, "二、单位经济：变动成本 %.3f 元，贡献毛利 %.3f 元，毛利率 %.1f%%\n", varCost, margin, margin/m["price_cny"]*100)
	fmt.Fprintf(&b, "   盈亏平衡 %.0f 单/月；LTV %.2f 元；LTV/CAC %.2f；CAC 回本 %.2f 月\n",
		fixedAt/margin, ltv, ltv/m["cac_cny"], m["cac_cny"]/monthMargin)

	allocRows := readRows(*alloc)
	var totalCPU float64
	for i, r := range allocRows {
		if len(r) != 2 {
			die("分摊第 %d 列数不对，要 2 列，收到 %d", i+2, len(r))
		}
		totalCPU += number(r[1], "分摊表 cpu_seconds")
	}
	if totalCPU <= 0 {
		die("分摊表 CPU-秒合计必须大于 0")
	}
	fmt.Fprintf(&b, "三、共享平台 %.0f 元按 CPU-秒分摊（合计 %.0f CPU-秒）\n", shared, totalCPU)
	for _, r := range allocRows {
		cpu := number(r[1], "分摊表 cpu_seconds")
		fmt.Fprintf(&b, "   %s：%.1f%% → %.0f 元/月\n", r[0], cpu/totalCPU*100, cpu/totalCPU*shared)
	}
	fmt.Fprintf(&b, "四、换分母：同一笔 %.0f 元，按订单 %.4f 元/单，按活跃用户 %.4f 元/人·月\n",
		infraTotal, infraTotal/m["orders"], infraTotal/m["active_users"])

	if *out == "" {
		fmt.Print(b.String())
		fmt.Println("（dry-run：未写文件；加 -out report.txt 才落盘）")
		return
	}
	if err := os.WriteFile(*out, []byte(b.String()), 0644); err != nil {
		die("写报告失败: %v", err)
	}
	fmt.Printf("已写入 %s（%d 字节）；旧报告建议用不同文件名保留，不覆盖\n", *out, b.Len())
}
