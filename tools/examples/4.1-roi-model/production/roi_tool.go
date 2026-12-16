// ROI 评估工具（生产版）：读业务基线 CSV，按可信度分级折扣算年收益，输出决策。
// 对应正文 4.1「生产版」。真实组件：远程 Ubuntu 24.04.1 + Docker 29.10.2 + golang:1.24-alpine。
package main

import (
	"encoding/csv"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// 证据分级折扣：A/B/C/D 级 ×1.0/×0.7/×0.5/×0；D 级不进 ROI。
var gradeFactor = map[string]float64{"A": 1.0, "B": 0.7, "C": 0.5, "D": 0.0}

type project struct {
	name, grade string
	raw         float64 // 未折扣年收益（万元）
	years       int
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: roi_tool <baseline.csv>")
		os.Exit(2)
	}
	f, err := os.Open(os.Args[1])
	if err != nil {
		fmt.Fprintf(os.Stderr, "open csv: %v\n", err)
		os.Exit(1)
	}
	defer f.Close()

	r := csv.NewReader(f)
	rows, err := r.ReadAll()
	if err != nil {
		fmt.Fprintf(os.Stderr, "parse csv: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("name,grade,raw_wan,factor,discounted_wan,3y_pv_wan,decision")
	total := 0.0
	for _, row := range rows[1:] { // 跳过表头
		if len(row) != 4 {
			fmt.Fprintf(os.Stderr, "bad row (want 4 cols): %q\n", strings.Join(row, ","))
			os.Exit(1)
		}
		p := project{name: row[0], grade: strings.ToUpper(strings.TrimSpace(row[1]))}
		p.raw, err = strconv.ParseFloat(row[2], 64)
		if err != nil {
			fmt.Fprintf(os.Stderr, "bad raw for %s: %v\n", p.name, err)
			os.Exit(1)
		}
		p.years, err = strconv.Atoi(row[3])
		if err != nil {
			fmt.Fprintf(os.Stderr, "bad years for %s: %v\n", p.name, err)
			os.Exit(1)
		}
		factor, ok := gradeFactor[p.grade]
		if !ok {
			fmt.Fprintf(os.Stderr, "unknown grade %q for %s (want A/B/C/D)\n", p.grade, p.name)
			os.Exit(1)
		}
		discounted := p.raw * factor
		// 折现：按 10% 逐年折，years 年累计系数
		pvFactor := 0.0
		df := 1.0
		for y := 0; y < p.years; y++ {
			df /= 1.10
			pvFactor += df
		}
		pv := discounted * pvFactor
		decision := "GO"
		if p.grade == "D" || discounted < 0 {
			decision = "NO-GO"
		} else {
			total += pv
		}
		fmt.Printf("%s,%s,%.1f,%.1f,%.1f,%.2f,%s\n",
			p.name, p.grade, p.raw, factor, discounted, pv, decision)
	}
	fmt.Printf("TOTAL_PV_GO=%.2f_wan\n", total)
}
