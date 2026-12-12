package main

// 生产版：从 CSV 账单导出读明细，算总额、按标签归因、无主成本占比、下月预算。
// 真实云厂商（AWS Cost Explorer / 阿里云账单）都能导出成这张表：
//   service,qty,price,tag
// 一行 = 一个服务在某个归属标签下的一段用量；空 tag = 无主。
// 跑法：go run . -bill bill.csv -orders 545000 -growth 0.06 -planned 6000
import (
	"encoding/csv"
	"flag"
	"fmt"
	"os"
	"strconv"
)

type line struct {
	service string
	qty     float64
	price   float64
	tag     string
}

func load(path string) ([]line, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := csv.NewReader(f)
	rows, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	var out []line
	for i, row := range rows {
		if i == 0 { // 表头：service,qty,price,tag
			continue
		}
		if len(row) != 4 {
			return nil, fmt.Errorf("第 %d 行有 %d 列，期望 4 列：%v", i+1, len(row), row)
		}
		qty, err := strconv.ParseFloat(row[1], 64)
		if err != nil {
			return nil, fmt.Errorf("第 %d 行 qty=%q 不是数字：%w", i+1, row[1], err)
		}
		price, err := strconv.ParseFloat(row[2], 64)
		if err != nil {
			return nil, fmt.Errorf("第 %d 行 price=%q 不是数字：%w", i+1, row[2], err)
		}
		out = append(out, line{row[0], qty, price, row[3]})
	}
	return out, nil
}

func main() {
	bill := flag.String("bill", "bill.csv", "账单 CSV 路径")
	orders := flag.Float64("orders", 545000, "本月订单数（算单位成本用）")
	growth := flag.Float64("growth", 0.06, "下月业务增长假设")
	planned := flag.Float64("planned", 6000, "已批准的计划变更金额")
	dryRun := flag.Bool("dry-run", false, "只校验 CSV 不产出报表（showback 试点用）")
	flag.Parse()

	ls, err := load(*bill)
	if err != nil {
		fmt.Fprintln(os.Stderr, "读账单失败：", err)
		os.Exit(1)
	}
	if *dryRun {
		fmt.Printf("dry-run：仅校验，读到 %d 行明细，未产出归因报表、未写任何系统\n", len(ls))
		return
	}

	var total, untagged float64
	byTag := map[string]float64{}
	for _, l := range ls {
		c := l.qty * l.price
		total += c
		if l.tag == "" {
			untagged += c
		} else {
			byTag[l.tag] += c
		}
	}
	fmt.Printf("本月总额 %.0f 元，%0.f 单 → 单位成本 %.2f 元/单\n", total, *orders, total/(*orders))
	fmt.Printf("归因覆盖率 %.1f%%（目标 ≥95%%）；无主成本 %.0f 元\n",
		(total-untagged)/total*100, untagged)
	for tag, c := range byTag {
		fmt.Printf("  标签 %-8s %8.0f 元\n", tag, c)
	}
	forecast := total*(1+*growth) + *planned
	fmt.Printf("下月预算 = %.0f × (1+%.0f%%) + %.0f = %.0f 元\n",
		total, *growth*100, *planned, forecast)
}
