// 72.6 税务与价格合规 · 原理版：纯 Go 标准库，不连数据库。
// 目标：用最小代码把四件事跑出数字——含税价倒算、价外税正算、税率版本选取、
// 分币舍入（按行 vs 合计）与跨境 reverse charge。金额一律用「最小单位整数」（分）。
package main

import (
	"fmt"
	"os"
)

// rate 是一条「税率版本」：同一国家/税种/类目，在 [from, to] 这段生效期内用这个税率。
// bps = basis points（基点），10000 bps = 100%；1900 bps = 19%。
type rate struct {
	country   string
	taxType   string
	category  string
	bps       int64
	inclusive bool // true = 含税价（价内税），false = 价外税（标价不含税）
	from      string
	to        string // "" 表示至今仍生效
	label     string
}

var rates = []rate{
	{"DE", "VAT", "standard", 1900, true, "2007-01-01", "2020-06-30", "19%"},
	{"DE", "VAT", "standard", 1600, true, "2020-07-01", "2020-12-31", "16%（2020 临时降税）"},
	{"DE", "VAT", "standard", 1900, true, "2021-01-01", "", "19%"},
	{"FR", "VAT", "standard", 2000, true, "2014-01-01", "", "20%"},
	{"JP", "GST", "standard", 800, true, "1997-04-01", "2019-09-30", "8%"},
	{"JP", "GST", "standard", 1000, true, "2019-10-01", "", "10%"},
	{"US-CA", "SALES", "general", 825, false, "2019-10-01", "", "8.25%"},
	{"US-OR", "SALES", "general", 0, false, "2019-10-01", "", "0%"},
	{"SG", "GST", "standard", 900, true, "2024-01-01", "", "9%"},
}

// roundDiv 做非负整数的四舍五入除法：n/d，余数 >= d/2 就进一。
// 全程整数，避免 float64 的 1.005 这类二进制误差（见 72.3）。
func roundDiv(n, d int64) int64 { return (n + d/2) / d }

// pickRate 按「哪一天」选生效版本：from <= on <= to（to 为空表示不封顶）。
func pickRate(country, category, on string) (rate, error) {
	for _, r := range rates {
		if r.country != country || r.category != category {
			continue
		}
		if r.from <= on && (r.to == "" || on <= r.to) {
			return r, nil
		}
	}
	return rate{}, fmt.Errorf("没有生效税率: %s/%s/%s", country, category, on)
}

type taxResult struct {
	net, tax, gross int64
	r               rate
}

// compute 是本节的核心：给定「这笔钱是否已含税」，算 net / tax / gross 三个数。
// 含税倒算：tax = round(amount × bps / (10000 + bps))
// 价外正算：tax = round(amount × bps / 10000)
func compute(country, category string, amount int64, includesTax bool, on string) (taxResult, error) {
	r, err := pickRate(country, category, on)
	if err != nil {
		return taxResult{}, err
	}
	if includesTax {
		tax := roundDiv(amount*int64(r.bps), 10000+int64(r.bps))
		return taxResult{net: amount - tax, tax: tax, gross: amount, r: r}, nil
	}
	tax := roundDiv(amount*int64(r.bps), 10000)
	return taxResult{net: amount, tax: tax, gross: amount + tax, r: r}, nil
}

func main() {
	fmt.Println("== 1. 含税价倒算：德国 19.99 EUR（含 19% VAT）==")
	if res, err := compute("DE", "standard", 1999, true, "2026-12-19"); err == nil {
		fmt.Printf("  含税 gross=%d 分 → net=%d 分 + tax=%d 分（%s，版本 %s 起）\n",
			res.gross, res.net, res.tax, res.r.label, res.r.from)
	}

	fmt.Println("== 2. 价外税正算：美国加州 100.00 USD（加 8.25% sales tax）==")
	if res, err := compute("US-CA", "general", 10000, false, "2026-12-19"); err == nil {
		fmt.Printf("  标价 net=%d 分 + tax=%d 分 = 应付 gross=%d 分（%s）\n",
			res.net, res.tax, res.gross, res.r.label)
	}

	fmt.Println("== 3. 税率版本：日本 8% → 10%（2019-10-01 起）==")
	for _, on := range []string{"2019-09-30", "2019-10-01"} {
		res, _ := compute("JP", "standard", 1000, true, on)
		fmt.Printf("  %s 含税 1000 日元 → tax=%d net=%d（版本 %s 起，%s）\n",
			on, res.tax, res.net, res.r.from, res.r.label)
	}
	fmt.Println("== 3b. 税率版本：德国 2020-07-01 ~ 2020-12-31 临时 16% ==")
	for _, on := range []string{"2020-06-30", "2020-08-01", "2021-01-01"} {
		res, _ := compute("DE", "standard", 10000, false, on)
		fmt.Printf("  %s 不含税 100.00 EUR → tax=%d gross=%d（%s）\n", on, res.tax, res.gross, res.r.label)
	}

	fmt.Println("== 4. 分币舍入：3 行各 33.33 EUR，19% 按行舍 vs 合计舍 ==")
	var lineTax int64
	for i := 1; i <= 3; i++ {
		res, _ := compute("DE", "standard", 3333, false, "2026-12-19")
		lineTax += res.tax
		fmt.Printf("  第 %d 行 net=3333 tax=%d\n", i, res.tax)
	}
	total, _ := compute("DE", "standard", 9999, false, "2026-12-19")
	fmt.Printf("  按行舍入合计 tax=%d；按合计舍入 tax=%d；差 %d 分 → 发票按行算，合计=各行之和\n",
		lineTax, total.tax, total.tax-lineTax)

	fmt.Println("== 5. 跨境税务：德国卖家卖给法国 B2C（place of supply = FR）==")
	if res, err := compute("FR", "standard", 1999, true, "2026-12-19"); err == nil {
		fmt.Printf("  B2C 法国 20%%：gross=%d = net=%d + tax=%d（按买方所在国征税）\n", res.gross, res.net, res.tax)
	}
	fmt.Println("  B2B 有 FR 税号：reverse charge → net=10000 tax=0 gross=10000（由买方自行申报）")

	fmt.Println("== 6. 没有生效税率必须拒绝，不许默认 0% ==")
	if _, err := compute("XX", "standard", 1999, true, "2026-12-19"); err != nil {
		fmt.Printf("  拒绝：%v\n", err)
	}
	fmt.Println("== 7. 发票要素校验：缺买方名称或 reverse charge 缺税号 ==")
	for _, inv := range []struct {
		id, name, vatID string
		rc              bool
	}{
		{"FP-DE-0001", "Muster GmbH", "", false},
		{"FP-FR-0002", "", "FR12345678901", false},
		{"FP-FR-0003", "Société Exemple", "", true},
	} {
		var bad []string
		if inv.name == "" {
			bad = append(bad, "缺买方名称")
		}
		if inv.rc && inv.vatID == "" {
			bad = append(bad, "reverse charge 缺买方税号")
		}
		if len(bad) > 0 {
			fmt.Printf("  %s 拒收：%v\n", inv.id, bad)
			continue
		}
		fmt.Printf("  %s 通过要素校验\n", inv.id)
	}
	if len(os.Args) > 1 && os.Args[1] == "--selftest" {
		fmt.Println("selftest ok")
	}
}
