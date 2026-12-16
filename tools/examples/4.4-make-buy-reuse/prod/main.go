// 生产版：把成本项与初始/退出成本放进 CSV（合同与账单的入口），程序读 CSV 算账。
// 改报价只改 CSV、不改代码；覆盖/漏项会在这里直接报错，而不是算出一个看似合理
// 的错数。用法：go run . <目录>（目录内含 params.csv 与 init.csv）。
package main

import (
	"encoding/csv"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
)

type item struct {
	name   string
	base   float64 // monthly：首年每月；yearly：首年总额
	grow   float64 // 每个合同年涨幅
	yearly bool
}

type plan struct {
	name  string
	init  float64
	exit  float64
	items []item
}

func mustFloat(s, where string) float64 {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		fmt.Fprintf(os.Stderr, "参数错误 %s：%q 不是数字（%v）\n", where, s, err)
		os.Exit(2)
	}
	return v
}

func readCSV(path string) [][]string {
	f, err := os.Open(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "读不到 %s：%v\n", path, err)
		os.Exit(2)
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		fmt.Fprintf(os.Stderr, "解析 %s 失败：%v\n", path, err)
		os.Exit(2)
	}
	return rows
}

// 将 yearly 项折成首年每月（除以 12），与 monthly 项统一到「月成本」口径。
func monthlyOf(it item) float64 {
	if it.yearly {
		return it.base / 12
	}
	return it.base
}

func load(dir string) map[string]*plan {
	plans := map[string]*plan{}
	initRows := readCSV(filepath.Join(dir, "init.csv"))
	for _, r := range initRows[1:] {
		plans[r[0]] = &plan{name: r[0], init: mustFloat(r[1], "init:"+r[0]), exit: mustFloat(r[2], "exit:"+r[0])}
	}
	seen := map[string]bool{}
	for _, r := range readCSV(filepath.Join(dir, "params.csv"))[1:] {
		// 列：plan,item,value,grow,kind
		p, ok := plans[r[0]]
		if !ok {
			fmt.Fprintf(os.Stderr, "params.csv 里的方案 %q 在 init.csv 没有初始成本——漏项\n", r[0])
			os.Exit(2)
		}
		seen[r[0]] = true
		if r[4] != "monthly" && r[4] != "yearly" {
			fmt.Fprintf(os.Stderr, "第 %q 行的 kind=%q 只能是 monthly 或 yearly\n", r[1], r[4])
			os.Exit(2)
		}
		p.items = append(p.items, item{r[1], mustFloat(r[2], r[1]), mustFloat(r[3], r[1]+" grow"), r[4] == "yearly"})
	}
	for name := range plans {
		if !seen[name] {
			fmt.Fprintf(os.Stderr, "方案 %q 只有初始成本、没有成本项——漏项\n", name)
			os.Exit(2)
		}
	}
	return plans
}

func monthCost(p *plan, m int) float64 {
	y := m / 12
	s := 0.0
	for _, it := range p.items {
		s += monthlyOf(it) * math.Pow(1+it.grow, float64(y))
	}
	return s
}

func cum(p *plan, m int) float64 {
	s := p.init
	for i := 0; i < m; i++ {
		s += monthCost(p, i)
	}
	return s
}

func payback(self, buy *plan) int {
	for m := 1; m <= 36; m++ {
		if cum(self, m) < cum(buy, m) {
			return m
		}
	}
	return 0
}

func main() {
	dir := "."
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	plans := load(dir)
	for _, name := range []string{"self", "buy", "reuse"} {
		p, ok := plans[name]
		if !ok {
			fmt.Fprintf(os.Stderr, "缺少方案 %q\n", name)
			os.Exit(2)
		}
		fmt.Printf("%s 三年 %.1f 万（初始 %.1f + 退出 %.1f）\n", name, cum(p, 36), p.init, p.exit)
	}
	if m := payback(plans["self"], plans["buy"]); m > 0 {
		fmt.Printf("回本点：第 %d 月\n", m)
	} else {
		fmt.Println("回本点：36 月内不回本")
	}
}
