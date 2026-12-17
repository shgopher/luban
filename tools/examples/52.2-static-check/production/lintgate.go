package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// staticcheck 默认输出：/path/file.go:12:5: message (SA5000)
var lineRE = regexp.MustCompile(`^(.+):(\d+):(\d+): (.+) \(([A-Z]+[0-9]+)\)$`)

type finding struct {
	file, code, msg string
	line            int
}

// key 不含行号：插入几行代码不应该让整份基线失效。
func (f finding) key() string { return f.file + "\t" + f.code + "\t" + f.msg }

func parse(path string) ([]finding, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	root, _ := filepath.Abs(".")
	var out []finding
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		m := lineRE.FindStringSubmatch(line)
		if m == nil {
			// 基线文件是 file\tcode\tmsg，也接受，便于 -update 直接生成。
			if parts := strings.Split(line, "\t"); len(parts) == 3 {
				out = append(out, finding{file: parts[0], code: parts[1], msg: parts[2]})
			}
			continue
		}
		var ln int
		fmt.Sscanf(m[2], "%d", &ln)
		// 归一化到仓库相对路径：CI 与本机的绝对路径不同，基线才能通用。
		file := m[1]
		if rel, err := filepath.Rel(root, file); err == nil && !strings.HasPrefix(rel, "..") {
			file = rel
		}
		out = append(out, finding{file: file, line: ln, code: m[5], msg: m[4]})
	}
	return out, sc.Err()
}

func main() {
	baselinePath := flag.String("baseline", "lint-baseline.txt", "基线文件")
	reportPath := flag.String("report", "lint-report.txt", "本次扫描输出")
	update := flag.Bool("update", false, "用本次结果覆盖基线")
	flag.Parse()

	report, err := parse(*reportPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "读取报告失败:", err)
		os.Exit(2)
	}
	base, err := parse(*baselinePath)
	if err != nil && !os.IsNotExist(err) {
		fmt.Fprintln(os.Stderr, "读取基线失败:", err)
		os.Exit(2)
	}
	known := make(map[string]bool, len(base))
	for _, f := range base {
		known[f.key()] = true
	}
	seen := make(map[string]bool, len(report))
	var added []finding
	for _, f := range report {
		seen[f.key()] = true
		if !known[f.key()] {
			added = append(added, f)
		}
	}
	var fixed int
	for _, f := range base {
		if !seen[f.key()] {
			fixed++
		}
	}

	if *update {
		keys := make([]string, 0, len(seen))
		for k := range seen {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		out, _ := os.Create(*baselinePath)
		defer out.Close()
		for _, k := range keys {
			fmt.Fprintln(out, k)
		}
		fmt.Printf("基线已更新：%d 条\n", len(keys))
		return
	}

	fmt.Printf("基线 %d 条，本次 %d 条，新增 %d 条，已修复 %d 条\n", len(base), len(report), len(added), fixed)
	for i, f := range added {
		if i == 10 {
			fmt.Printf("……另有 %d 条新增未显示\n", len(added)-10)
			break
		}
		fmt.Printf("  NEW %s:%d %s %s\n", f.file, f.line, f.code, f.msg)
	}
	if len(added) > 0 {
		os.Exit(1)
	}
}
