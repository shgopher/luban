package main

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// 读 | 分隔的纯文本：每行一条记录，字段之间用 | 分开。
func load(dir, name string) [][]string {
	b, _ := os.ReadFile(filepath.Join(dir, name))
	var out [][]string
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		out = append(out, strings.Split(line, "|"))
	}
	return out
}

// 只认 INSERT ... SELECT ... FROM/JOIN 的最小子集；看不懂就报错，不猜边。
func parse(sql string) (string, []string, error) {
	if regexp.MustCompile(`(?i)\bWITH\b|FROM\s*\(`).MatchString(sql) {
		return "", nil, fmt.Errorf("含 WITH/子查询，当前解析器不支持")
	}
	m := regexp.MustCompile(`(?i)INSERT\s+INTO\s+(\w+)`).FindStringSubmatch(sql)
	if m == nil {
		return "", nil, fmt.Errorf("找不到 INSERT INTO 目标表")
	}
	var src []string
	for _, s := range regexp.MustCompile(`(?i)\b(?:FROM|JOIN)\s+(\w+)`).FindAllStringSubmatch(sql, -1) {
		if s[1] != m[1] {
			src = append(src, s[1])
		}
	}
	return m[1], src, nil
}

// 从 start 出发做广度优先遍历：先记一层下游，再看它们还有没有下游。
func downstream(start string, g map[string][]string) (out []string) {
	seen, q := map[string]bool{start: true}, []string{start}
	for len(q) > 0 {
		for _, t := range g[q[0]] {
			if !seen[t] {
				seen[t], out, q = true, append(out, t), append(q, t)
			}
		}
		q = q[1:]
	}
	return
}

func main() {
	dir := os.Args[1]
	edges, colEdges, target := map[string][]string{}, map[string][]string{}, map[string]string{}
	var bad []string
	for _, r := range load(dir, os.Args[2]) {
		tgt, src, err := parse(r[1])
		if err != nil {
			bad = append(bad, r[0]+": "+err.Error())
			continue
		}
		target[r[0]] = tgt
		for _, s := range src {
			edges[s] = append(edges[s], tgt)
		}
	}
	for _, r := range load(dir, "colmap.psv") {
		if target[r[0]] != "" {
			colEdges[r[2]] = append(colEdges[r[2]], target[r[0]]+"."+r[1])
		}
	}
	fmt.Println("=== 表级血缘 ===")
	for _, s := range slices.Sorted(maps.Keys(edges)) {
		for _, t := range edges[s] {
			fmt.Printf("  %s -> %s\n", s, t)
		}
	}
	impact, colImpact := downstream("ods_orders", edges), downstream("ods_orders.amount", colEdges)
	fmt.Printf("=== 改 ods_orders 的影响面 ===\n  %d 个下游：%s\n", len(impact), strings.Join(impact, " → "))
	fmt.Printf("=== 改 ods_orders.amount 的列级影响 ===\n  %d 个下游：%s\n", len(colImpact), strings.Join(colImpact, " → "))
	fmt.Println("=== 解析失败（fail-closed，不发布该任务血缘）===")
	if len(bad) == 0 {
		fmt.Println("  无")
	}
	for _, b := range bad {
		fmt.Println("  " + b)
	}
}
