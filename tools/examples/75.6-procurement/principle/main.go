// 75.6 采购与供应商协同 · 原理版：纯 Go 标准库，不连数据库。
// 两笔账：供应商季度绩效（按批次 OTD 与按件数 OTD 不是一回事）、
// 采购单 / 收货单 / 发票 的三单匹配（数量、单价、容差、可付金额）。
// 金额一律用「分」的整数，避免浮点误差。
package main

import (
	"fmt"
	"sort"
)

// performance 是一个供应商一个季度的交付汇总。
type performance struct {
	vendor      string
	batches     int // 总批次数
	ontimeBatch int // 准时批次数
	totalQty    int // 总件数
	ontimeQty   int // 准时批次的件数
	qualified   int // 合格件数
	priceLines  int // 发票行数
	priceOK     int // 单价与合同一致的行数
}

func pct(a, b int) float64 {
	return float64(int(float64(a)*1000/float64(b)+0.5)) / 10 // 保留 1 位小数
}

// score = 按件 OTD × 0.5 + 质量合格率 × 0.3 + 单价一致率 × 0.2
func score(p performance) float64 {
	s := 0.5*pct(p.ontimeQty, p.totalQty) + 0.3*pct(p.qualified, p.totalQty) + 0.2*pct(p.priceOK, p.priceLines)
	return float64(int(s*10+0.5)) / 10
}

func grade(s float64) string {
	switch {
	case s >= 92:
		return "优选"
	case s >= 85:
		return "合格"
	default:
		return "淘汰观察"
	}
}

// 容差：超收不超过采购单数量的 2%；单价差异不超过 0.5%（基点数，10000 = 100%）。
const (
	overReceiveBps = 200
	priceTolBps    = 50
)

type poLine struct {
	poID   string
	qty    int
	price  int64 // 分/件
	recv   int   // 实收
	qual   int   // 合格实收
	invQty int   // 发票数量
	invPrc int64 // 发票单价
}

// match 返回（状态、应付分、差异分、原因）。
func match(l poLine) (string, int64, int64, string) {
	invTotal := int64(l.invQty) * l.invPrc
	maxRecv := l.qty + l.qty*overReceiveBps/10000
	// 可付数量的口径：发票数量、合格实收、采购上限（含超收容差）三者取小。
	payQty := l.invQty
	if l.qual < payQty {
		payQty = l.qual
	}
	if maxRecv < payQty {
		payQty = maxRecv
	}
	payable := int64(payQty) * l.price // 单价一律按合同价，不按发票价
	if l.recv > maxRecv {
		return "挂起", payable, invTotal - payable, fmt.Sprintf("超收 %d 件（%.2f%%）超出容差 2%%，上限 %d 件", l.recv-l.qty, 100*float64(l.recv-l.qty)/float64(l.qty), maxRecv)
	}
	diffBps := l.invPrc - l.price
	if diffBps < 0 {
		diffBps = -diffBps
	}
	if diffBps*10000 > l.price*priceTolBps {
		return "挂起", payable, invTotal - payable, fmt.Sprintf("发票单价 %d 分与合同价 %d 分差 %.1f%% > 0.5%%", l.invPrc, l.price, 100*float64(diffBps)/float64(l.price))
	}
	if l.qual < l.invQty {
		return "挂起", payable, invTotal - payable, fmt.Sprintf("合格实收 %d 件 < 发票 %d 件，短 %d 件", l.qual, l.invQty, l.invQty-l.qual)
	}
	if l.recv > l.qty {
		return "通过（容差内）", payable, invTotal - payable, fmt.Sprintf("超收 %d 件在 2%% 容差内", l.recv-l.qty)
	}
	return "通过", payable, invTotal - payable, "三单一致"
}

func yuan(c int64) string { return fmt.Sprintf("%.2f", float64(c)/100) }

func main() {
	fmt.Println("== 1. 供应商季度绩效 ==")
	perfs := []performance{
		{"S-A", 100, 98, 50006, 43806, 49750, 100, 96},
		{"S-B", 40, 34, 12000, 10200, 11760, 40, 37},
		{"S-C", 20, 12, 4000, 2400, 3800, 20, 18},
	}
	fmt.Println("供应商  批次  按批 OTD  按件 OTD  质量合格  单价一致  综合分  等级")
	for _, p := range perfs {
		fmt.Printf("%-7s %4d  %7.1f%%  %7.1f%%  %7.1f%%  %7.1f%%  %6.1f  %s\n",
			p.vendor, p.batches, pct(p.ontimeBatch, p.batches), pct(p.ontimeQty, p.totalQty),
			pct(p.qualified, p.totalQty), pct(p.priceOK, p.priceLines), score(p), grade(score(p)))
	}
	fmt.Println("说明：S-A 按批次 98.0% 像第一名，按件数只有 87.6%——晚到的是 2 批共 6,200 件的大单；评分必须按件数算 OTD。")

	fmt.Println()
	fmt.Println("== 2. 三单匹配（采购单 / 收货单 / 发票）==")
	lines := []poLine{
		{"PO-1001", 1200, 1250, 1250, 1240, 1250, 1250},
		{"PO-1002", 800, 800, 800, 800, 800, 800},
		{"PO-1003", 500, 2000, 500, 500, 500, 2050},
		{"PO-1004", 300, 500, 300, 290, 300, 500},
	}
	var invSum, paySum int64
	for _, l := range lines {
		st, pay, diff, reason := match(l)
		inv := int64(l.invQty) * l.invPrc
		invSum += inv
		paySum += pay
		fmt.Printf("%s 发票 %8s 元  应付 %8s 元  差异 %7s 元  %-8s %s\n",
			l.poID, yuan(inv), yuan(pay), yuan(diff), st, reason)
	}
	fmt.Printf("合计：发票 %s 元，应付 %s 元，挂起差异 %s 元\n", yuan(invSum), yuan(paySum), yuan(invSum-paySum))

	fmt.Println()
	fmt.Println("== 3. 只看总金额的对照 ==")
	for _, l := range lines {
		poTotal := int64(l.qty) * l.price
		inv := int64(l.invQty) * l.invPrc
		if inv <= poTotal {
			fmt.Printf("%s 只看金额：发票 %s ≤ 采购单 %s → 通过", l.poID, yuan(inv), yuan(poTotal))
			if l.qual < l.qty {
				fmt.Printf("；但合格实收只有 %d 件，多付 %s 元", l.qual, yuan(int64(l.qty-l.qual)*l.price))
			}
			fmt.Println()
		}
	}

	fmt.Println()
	fmt.Println("== 4. 容差边界 ==")
	fmt.Printf("PO-1001 超收 %d 件 = %.2f%%，容差 2%% = %d 件，超出 %d 件\n",
		50, 100*50.0/1200, 1200*2/100, 50-1200*2/100)
	fmt.Printf("PO-1003 单价差 %d 分 = %.1f%%，容差 0.5%% = %.1f 分，超出 %.1f 分\n",
		50, 100*50.0/2000, 0.005*2000, 50-0.005*2000)
	names := []string{}
	for _, l := range lines {
		names = append(names, l.poID)
	}
	sort.Strings(names)
	fmt.Println("处理顺序（按 PO 号排序，避免并发加锁顺序不一致）：", names)
}
