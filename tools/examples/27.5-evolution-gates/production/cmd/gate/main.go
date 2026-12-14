// 生产版：吃真实 go list -e 的输出，按 rules.json 判阶段闸门。
// 退出码：0=通过；1=门禁未过；2=配置/输入错误。
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
)

type rules struct {
	Module        string   `json:"module"`
	Stage         int      `json:"stage"`
	Target        string   `json:"target"`
	InternalMark  string   `json:"internalMark"`
	MaxViolations int      `json:"maxViolations"`
	MaxCycles     int      `json:"maxCycles"`
	MaxImpact     int      `json:"maxImpact"`
	Whitelist     []string `json:"whitelist"`
}

type edge struct{ from, to string }

func rel(prefix, pkg string) (string, bool) {
	if !strings.HasPrefix(pkg, prefix+"/") {
		return "", false
	}
	return strings.TrimPrefix(pkg, prefix+"/"), true
}

func owner(pkg string) string {
	parts := strings.Split(pkg, "/")
	if parts[0] == "internal" && len(parts) > 1 {
		return parts[1]
	}
	return parts[0]
}

func main() {
	depsPath := flag.String("deps", "", "go list -e -f '{{.ImportPath}} {{join .Imports \" \"}}' ./... 的输出文件")
	rulesPath := flag.String("rules", "", "阶段规则 JSON")
	dryRun := flag.Bool("dry-run", false, "只报告，不阻断（回滚演练用）")
	flag.Parse()

	if *depsPath == "" || *rulesPath == "" {
		fmt.Println("用法: gate -deps deps.txt -rules rules.json [-dry-run]")
		os.Exit(2)
	}
	rb, err := os.ReadFile(*rulesPath)
	if err != nil {
		fmt.Println("rules 读取失败:", err)
		os.Exit(2)
	}
	var r rules
	if err := json.Unmarshal(rb, &r); err != nil {
		fmt.Println("rules 解析失败:", err)
		os.Exit(2)
	}
	df, err := os.Open(*depsPath)
	if err != nil {
		fmt.Println("deps 读取失败:", err)
		os.Exit(2)
	}
	defer df.Close()

	var edges []edge
	sc := bufio.NewScanner(df)
	for line := 1; sc.Scan(); line++ {
		fields := strings.Fields(sc.Text())
		if len(fields) == 0 {
			continue
		}
		from, ok := rel(r.Module, fields[0])
		if !ok {
			fmt.Printf("deps L%d: 包 %s 不属于模块 %s\n", line, fields[0], r.Module)
			os.Exit(2)
		}
		for _, imp := range fields[1:] {
			if to, ok := rel(r.Module, imp); ok {
				edges = append(edges, edge{from, to})
			}
		}
	}
	if err := sc.Err(); err != nil {
		fmt.Println("deps 扫描失败:", err)
		os.Exit(2)
	}

	allow := map[string]bool{}
	for _, w := range r.Whitelist {
		allow[w] = true
	}
	violations := []string{}
	for _, e := range edges {
		if strings.HasSuffix(e.to, r.InternalMark) && owner(e.to) != owner(e.from) {
			id := e.from + "->" + e.to
			if !allow["violation:"+id] {
				violations = append(violations, id)
			}
		}
	}
	cycles := []string{}
	for _, a := range edges {
		for _, b := range edges {
			if a.from == b.to && a.to == b.from && a.from < a.to {
				id := a.from + "<->" + a.to
				if !allow["cycle:"+id] {
					cycles = append(cycles, id)
				}
			}
		}
	}
	fanIn := map[string]map[string]bool{}
	for _, e := range edges {
		if fanIn[e.to] == nil {
			fanIn[e.to] = map[string]bool{}
		}
		fanIn[e.to][owner(e.from)] = true
	}
	targets := []string{}
	for t := range fanIn {
		targets = append(targets, t)
	}
	sort.Strings(targets)
	top, max := targets[0], len(fanIn[targets[0]])
	for _, t := range targets[1:] {
		if n := len(fanIn[t]); n > max {
			top, max = t, n
		}
	}
	changed := map[string]bool{owner(r.Target): true}
	for again := true; again; {
		again = false
		for _, e := range edges {
			if changed[owner(e.to)] && !changed[owner(e.from)] {
				changed[owner(e.from)] = true
				again = true
			}
		}
	}
	names := []string{}
	for n := range changed {
		names = append(names, n)
	}
	sort.Strings(names)
	sort.Strings(violations)
	sort.Strings(cycles)

	fmt.Printf("阶段: %d · 模块: %s\n", r.Stage, r.Module)
	fmt.Printf("跨模块 internal 违规: %d %v\n", len(violations), violations)
	fmt.Printf("模块级循环依赖: %d %v\n", len(cycles), cycles)
	fmt.Printf("最高扇入: %d (%s)\n", max, top)
	fmt.Printf("改动 %s 影响模块数: %d (%s)\n", r.Target, len(names), strings.Join(names, ","))

	bad := len(violations) > r.MaxViolations || len(cycles) > r.MaxCycles || len(names) > r.MaxImpact
	if bad && !*dryRun {
		fmt.Println("门禁: FAIL (exit 1)")
		os.Exit(1)
	}
	if bad {
		fmt.Println("门禁: DRY-RUN 仅报告 (exit 0)")
		return
	}
	fmt.Println("门禁: PASS (exit 0)")
}
