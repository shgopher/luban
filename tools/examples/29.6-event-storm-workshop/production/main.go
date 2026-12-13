package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"strings"
)

type note struct {
	context   string
	kind      string
	aggregate string
	text      string
}

type stat struct {
	evt, cmd, policy, read, hot, orphan int
	aggs                                map[string]bool
}

func main() {
	path := flag.String("wall", "wall.tsv", "TSV: 上下文<TAB>类型<TAB>聚合<TAB>文本")
	dry := flag.Bool("dry-run", false, "只报告，不按告警返回非零退出码")
	minRatio := flag.Float64("min-ratio", 0.6, "命令/事件比下限")
	maxRatio := flag.Float64("max-ratio", 1.5, "命令/事件比上限")
	hotPct := flag.Float64("hot-pct", 15, "热点密度上限（%）")
	maxEvt := flag.Int("max-evt", 12, "单个上下文事件数上限")
	flag.Parse()

	f, err := os.Open(*path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "打开清单失败:", err)
		os.Exit(2)
	}
	defer f.Close()

	valid := map[string]bool{
		"cmd": true, "evt": true, "policy": true,
		"read": true, "hot": true, "external": true,
	}
	var notes []note
	scanner := bufio.NewScanner(f)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimPrefix(scanner.Text(), "\ufeff") // 兼容带 BOM 的导出文件
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		cols := strings.Split(line, "\t")
		if len(cols) != 4 {
			fmt.Fprintf(os.Stderr, "第 %d 行：列数应为 4，实际 %d\n", lineNo, len(cols))
			os.Exit(2)
		}
		if !valid[cols[1]] {
			fmt.Fprintf(os.Stderr, "第 %d 行：未知类型 %q\n", lineNo, cols[1])
			os.Exit(2)
		}
		notes = append(notes, note{cols[0], cols[1], strings.TrimSpace(cols[2]), strings.TrimSpace(cols[3])})
	}
	if err := scanner.Err(); err != nil {
		fmt.Fprintln(os.Stderr, "读取清单失败:", err)
		os.Exit(2)
	}

	stats := map[string]*stat{}
	var order []string
	for _, n := range notes {
		s := stats[n.context]
		if s == nil {
			s = &stat{aggs: map[string]bool{}}
			stats[n.context] = s
			order = append(order, n.context)
		}
		switch n.kind {
		case "evt":
			s.evt++
			if n.aggregate == "" {
				s.orphan++
			}
		case "cmd":
			s.cmd++
		case "policy":
			s.policy++
		case "read":
			s.read++
		case "hot":
			s.hot++
		}
		if n.aggregate != "" {
			s.aggs[n.aggregate] = true
		}
	}

	fmt.Println("=== 事件风暴便利贴体检（生产版）===")
	fmt.Printf("%-12s %-4s %-4s %-4s %-6s %-4s %-9s %s\n",
		"上下文", "事件", "命令", "策略", "读模型", "热点", "命令/事件", "判定")
	warnings := 0
	for _, c := range order {
		s := stats[c]
		ratio := float64(s.cmd) / float64(max(s.evt, 1))
		total := s.evt + s.cmd + s.policy + s.read + s.hot
		verdict := "OK"
		switch {
		case s.orphan > 0:
			verdict = fmt.Sprintf("⚠ %d 个事件无聚合归属", s.orphan)
		case ratio < *minRatio:
			verdict = fmt.Sprintf("⚠ 命令/事件比 %.2f 过低", ratio)
		case ratio > *maxRatio:
			verdict = fmt.Sprintf("⚠ 命令/事件比 %.2f 过高", ratio)
		case float64(s.hot)*100/float64(total) > *hotPct:
			verdict = fmt.Sprintf("⚠ 热点密度 %.0f%%", float64(s.hot)*100/float64(total))
		case s.evt > *maxEvt:
			verdict = fmt.Sprintf("⚠ %d 个事件，边界可能还能再切", s.evt)
		}
		if verdict != "OK" {
			warnings++
		}
		fmt.Printf("%-12s %-4d %-4d %-4d %-6d %-4d %-9.2f %s\n",
			c, s.evt, s.cmd, s.policy, s.read, s.hot, ratio, verdict)
	}
	fmt.Printf("\n共 %d 张便利贴，%d 个上下文，%d 条告警\n", len(notes), len(stats), warnings)
	if *dry {
		fmt.Println("dry-run：只报告，退出码 0")
		return
	}
	if warnings > 0 {
		fmt.Println("strict：有告警，退出码 1")
		os.Exit(1)
	}
	fmt.Println("strict：无告警，退出码 0")
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
