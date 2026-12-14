// 原理版：只读一个「模块 依赖」文本，算四个退出指标。
// 跑法：go run . fixtures/before.txt user.internal
package main

import (
	"bufio"
	"fmt"
	"os"
	"sort"
	"strings"
)

type edge struct{ from, to string }

func module(pkg string) string {
	if i := strings.Index(pkg, "."); i >= 0 {
		return pkg[:i]
	}
	return pkg
}

func main() {
	if len(os.Args) != 3 {
		fmt.Println("用法: go run . <deps.txt> <改动包名>")
		os.Exit(2)
	}
	f, err := os.Open(os.Args[1])
	if err != nil {
		fmt.Println("打开失败:", err)
		os.Exit(2)
	}
	defer f.Close()

	var edges []edge
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		parts := strings.Fields(sc.Text())
		if len(parts) != 2 || strings.HasPrefix(parts[0], "#") {
			continue
		}
		edges = append(edges, edge{parts[0], parts[1]})
	}

	violations := 0
	for _, e := range edges {
		if strings.Contains(e.to, ".internal") && module(e.to) != e.from {
			violations++
		}
	}
	cycles := 0
	for _, a := range edges {
		for _, b := range edges {
			if a.from == b.to && a.to == b.from && a.from < a.to {
				cycles++
			}
		}
	}

	fanIn := map[string]map[string]bool{}
	for _, e := range edges {
		if fanIn[e.to] == nil {
			fanIn[e.to] = map[string]bool{}
		}
		fanIn[e.to][e.from] = true
	}
	targets := make([]string, 0, len(fanIn))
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

	changed := map[string]bool{module(os.Args[2]): true}
	for again := true; again; {
		again = false
		for _, e := range edges {
			if changed[module(e.to)] && !changed[module(e.from)] {
				changed[module(e.from)] = true
				again = true
			}
		}
	}
	names := make([]string, 0, len(changed))
	for n := range changed {
		names = append(names, n)
	}
	sort.Strings(names)

	fmt.Printf("跨模块 internal 违规: %d\n", violations)
	fmt.Printf("模块级循环依赖: %d\n", cycles)
	fmt.Printf("最高扇入: %d (%s)\n", max, top)
	fmt.Printf("改动 %s 影响模块数: %d (%s)\n", os.Args[2], len(names), strings.Join(names, ","))
}
