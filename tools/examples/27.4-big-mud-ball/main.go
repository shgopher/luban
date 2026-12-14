// 依赖体检器：输入是 `go list -e -f '{{.ImportPath}} {{join .Imports " "}}' ./...` 的输出。
// 报告三件事：循环依赖、跨模块 internal 违规依赖、最高扇入。
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
)

func load(path string) (map[string][]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	edges := make(map[string][]string)
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) == 0 {
			continue
		}
		// Go 会把编译错误混进输出；只认「包路径 + 若干 import 路径」这一行。
		if !strings.Contains(fields[0], ".") {
			continue
		}
		for _, dep := range fields[1:] {
			edges[fields[0]] = append(edges[fields[0]], dep)
		}
		if _, ok := edges[fields[0]]; !ok {
			edges[fields[0]] = []string{}
		}
	}
	return edges, sc.Err()
}

func sortedKeys(edges map[string][]string) []string {
	keys := make([]string, 0, len(edges))
	for k := range edges {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// findCycle 用三色标记找第一条环：0 未访问，1 在当前路径上，2 已走完。
func findCycle(edges map[string][]string) []string {
	state := make(map[string]int)
	var stack, found []string
	var dfs func(string) bool
	dfs = func(p string) bool {
		state[p] = 1
		stack = append(stack, p)
		for _, dep := range edges[p] {
			if state[dep] == 1 {
				i := 0
				for stack[i] != dep {
					i++
				}
				found = append(append([]string{}, stack[i:]...), dep)
				return true
			}
			if state[dep] == 0 && dfs(dep) {
				return true
			}
		}
		stack = stack[:len(stack)-1]
		state[p] = 2
		return false
	}
	for _, k := range sortedKeys(edges) {
		if state[k] == 0 && dfs(k) {
			return found
		}
	}
	return nil
}

// internalViolations：Go 规定 user/internal/... 只能被 example.com/shop/user/... 自己人 import。
func internalViolations(edges map[string][]string) []string {
	var out []string
	for p, deps := range edges {
		for _, dep := range deps {
			i := strings.Index(dep, "/internal/")
			if i < 0 {
				continue
			}
			owner := dep[:i]
			if p == owner || strings.HasPrefix(p, owner+"/") {
				continue
			}
			out = append(out, p+" -> "+dep)
		}
	}
	sort.Strings(out)
	return out
}

func maxFanIn(edges map[string][]string) (string, int) {
	in := make(map[string]int)
	for _, deps := range edges {
		for _, dep := range deps {
			in[dep]++
		}
	}
	best, n := "", 0
	for p, c := range in {
		if c > n || (c == n && p < best) {
			best, n = p, c
		}
	}
	return best, n
}

func main() {
	path := flag.String("deps", "", "go list -e -f 输出的依赖清单文件")
	dry := flag.Bool("dry-run", false, "只报告，不返回失败退出码")
	flag.Parse()
	if *path == "" {
		fmt.Fprintln(os.Stderr, "缺少 -deps 参数")
		os.Exit(2)
	}
	edges, err := load(*path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "读取依赖清单失败:", err)
		os.Exit(2)
	}
	cycle := findCycle(edges)
	bad := internalViolations(edges)
	top, n := maxFanIn(edges)
	if len(cycle) > 0 {
		fmt.Println("环: 1 条 (" + strings.Join(cycle, " -> ") + ")")
	} else {
		fmt.Println("环: 0 条")
	}
	fmt.Printf("跨模块内部依赖: %d 处\n", len(bad))
	for _, s := range bad {
		fmt.Println("  违规:", s)
	}
	fmt.Printf("最高扇入: %s = %d\n", top, n)
	if !*dry && (len(cycle) > 0 || len(bad) > 0) {
		os.Exit(1)
	}
}
