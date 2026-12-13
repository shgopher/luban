// 生产版：从真实 git log 读提交，算上下文共变率。
// 跑法：git log --pretty=format:__COMMIT__ --name-only | go run .
// -dry-run 只输出计数，不输出「边界可疑」，用于阈值附近的数据不足场景。
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
)

const marker = "__COMMIT__"

func contextOf(path string) string {
	ctx, _, ok := strings.Cut(strings.TrimSpace(path), "/")
	if !ok || ctx == "" || strings.HasPrefix(ctx, ".") {
		return ""
	}
	return ctx
}

func main() {
	dry := flag.Bool("dry-run", false, "只输出计数，不下边界结论")
	minCommits := flag.Int("min-commits", 3, "少于这个提交数就拒绝下结论")
	flag.Parse()

	var sets []map[string]bool
	total := map[string]int{}
	cur := map[string]bool{}
	started := false
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	flush := func() {
		if !started || len(cur) == 0 {
			cur = map[string]bool{}
			return
		}
		sets = append(sets, cur)
		for c := range cur {
			total[c]++
		}
		cur = map[string]bool{}
	}
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == marker {
			flush()
			started = true
			continue
		}
		// git log --name-only 把一次提交的多个路径放在同一行，用空格分隔。
		for _, path := range strings.Fields(line) {
			if c := contextOf(path); c != "" {
				cur[c] = true
			}
		}
	}
	flush()
	if err := sc.Err(); err != nil {
		fmt.Fprintf(os.Stderr, "读取 git log 失败：%v\n", err)
		os.Exit(1)
	}
	if len(total) == 0 {
		fmt.Fprintln(os.Stderr, "没有可用提交：确认在 Git 仓库里，且提交路径带 '/'（如 trade/order.go）")
		os.Exit(2)
	}
	if len(sets) < *minCommits {
		fmt.Fprintf(os.Stderr, "数据不足：只有 %d 次可用提交，少于 -min-commits=%d；不下边界结论\n", len(sets), *minCommits)
		os.Exit(3)
	}

	names := make([]string, 0, len(total))
	for c := range total {
		names = append(names, c)
	}
	sort.Strings(names)
	fmt.Printf("=== 各上下文被改动的提交数（共 %d 次提交）===\n", len(sets))
	for _, c := range names {
		fmt.Printf("%-14s %2d 次\n", c, total[c])
	}
	if *dry {
		fmt.Println("\n[dry-run] 只输出计数，不下边界结论")
		return
	}

	type result struct {
		a, b string
		both int
		rate float64
	}
	var rs []result
	for i, a := range names {
		for _, b := range names[i+1:] {
			both := 0
			for _, s := range sets {
				if s[a] && s[b] {
					both++
				}
			}
			if both == 0 {
				continue
			}
			m := total[a]
			if total[b] < m {
				m = total[b]
			}
			rs = append(rs, result{a, b, both, float64(both) / float64(m)})
		}
	}
	sort.Slice(rs, func(i, j int) bool { return rs[i].rate > rs[j].rate })
	fmt.Println("\n=== 两两共变率 = 同时改的次数 / min(各自次数) ===")
	for _, r := range rs {
		flag := ""
		if r.rate >= 0.6 {
			flag = "  ← 边界可疑：合并，或加防腐层"
		}
		fmt.Printf("%-12s × %-12s 共同改 %2d 次，共变率 %.2f%s\n", r.a, r.b, r.both, r.rate, flag)
	}
}
