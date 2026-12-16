// 4.2 生产版：读真实现金流 CSV，按可配置折现率算 NPV、回收期与累计。
// 只读输入、只写 stdout；-dry-run 只校验不计算，作为可退开关。
package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"math"
	"os"
	"strconv"
)

func main() {
	path := flag.String("csv", "cashflow.csv", "现金流 CSV：year,amount(万元)")
	rate := flag.Float64("rate", 0.10, "年折现率，必须 > -1")
	dry := flag.Bool("dry-run", false, "只校验 CSV 与参数，不计算")
	flag.Parse()

	if *rate <= -1 {
		fmt.Fprintf(os.Stderr, "error: rate=%g 非法，折现率必须 > -1（否则 1+rate 非正）\n", *rate)
		os.Exit(2)
	}
	f, err := os.Open(*path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: open %s: %v\n", *path, err)
		os.Exit(3)
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: parse csv: %v\n", err)
		os.Exit(4)
	}
	if len(rows) < 2 {
		fmt.Fprintf(os.Stderr, "error: csv 只有 %d 行，至少需要表头 + 1 行现金流\n", len(rows))
		os.Exit(5)
	}
	flows := make([]float64, 0, len(rows)-1)
	for i, r := range rows[1:] {
		if len(r) != 2 {
			fmt.Fprintf(os.Stderr, "error: 第 %d 行有 %d 列，期望 2 列(year,amount)\n", i+2, len(r))
			os.Exit(6)
		}
		amt, err := strconv.ParseFloat(r[1], 64)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: 第 %d 行 amount=%q 不是数字: %v\n", i+2, r[1], err)
			os.Exit(7)
		}
		flows = append(flows, amt)
	}
	fmt.Printf("validated rows=%d rate=%.2f mode=%s\n", len(flows), *rate, map[bool]string{true: "dry-run", false: "compute"}[*dry])
	if *dry {
		return
	}

	npv, cum := 0.0, 0.0
	paidAt := -1
	for t, cf := range flows {
		disc := cf / math.Pow(1+*rate, float64(t))
		npv += disc
		cum += cf
		fmt.Printf("Y%d amount=%+.1f disc=%+.4f cum=%+.1f\n", t, cf, disc, cum)
		if paidAt < 0 && cum >= 0 && t > 0 {
			paidAt = t
		}
	}
	fmt.Printf("NPV=%.4f 万 cumulative=%.1f 万 payback_year=%d\n", npv, cum, paidAt)
}
