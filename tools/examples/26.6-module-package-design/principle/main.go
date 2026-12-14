// 原理版：从真实 TSV 清单算 Ca / Ce / I / A / D，不用内存 map 伪造输入。
package main

import (
	"bufio"
	"flag"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
)

type pkg struct {
	name               string
	abstract, concrete int
	deps               []string
}

func load(path string) ([]pkg, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []pkg
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimPrefix(sc.Text(), "\ufeff")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		cols := strings.Split(line, "\t")
		if len(cols) == 3 { // 没有依赖的包，末列允许为空
			cols = append(cols, "")
		}
		if len(cols) != 4 {
			return nil, fmt.Errorf("bad row %q", line)
		}
		for i := range cols {
			cols[i] = strings.TrimSpace(cols[i])
		}
		a, _ := strconv.Atoi(cols[1])
		c, _ := strconv.Atoi(cols[2])
		var deps []string
		for _, d := range strings.Split(cols[3], ",") {
			if d = strings.TrimSpace(d); d != "" {
				deps = append(deps, d)
			}
		}
		out = append(out, pkg{cols[0], a, c, deps})
	}
	return out, sc.Err()
}

func main() {
	path := flag.String("deps", "deps.tsv", "依赖清单（TSV：包名/抽象数/具体数/依赖）")
	flag.Parse()
	pkgs, err := load(*path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "read deps:", err)
		os.Exit(2)
	}
	ca := map[string]int{}
	for _, p := range pkgs {
		for _, d := range p.deps {
			ca[d]++
		}
	}
	type row struct {
		name    string
		ce, ca  int
		i, a, d float64
	}
	rows := make([]row, 0, len(pkgs))
	for _, p := range pkgs {
		ce := len(p.deps)
		total := p.abstract + p.concrete
		a, i := 0.0, 0.0
		if total > 0 {
			a = float64(p.abstract) / float64(total)
		}
		if ce+ca[p.name] > 0 {
			i = float64(ce) / float64(ce+ca[p.name])
		}
		rows = append(rows, row{p.name, ce, ca[p.name], i, a, math.Abs(a + i - 1)})
	}
	sort.Slice(rows, func(x, y int) bool { return rows[x].d > rows[y].d })
	fmt.Printf("%-14s %3s %3s %6s %6s %6s\n", "包", "Ce", "Ca", "I", "A", "D")
	for _, r := range rows {
		flag := ""
		if r.d > 0.5 {
			flag = "  ← 偏离主序列"
		}
		fmt.Printf("%-14s %3d %3d %6.2f %6.2f %6.2f%s\n", r.name, r.ce, r.ca, r.i, r.a, r.d, flag)
	}
}
