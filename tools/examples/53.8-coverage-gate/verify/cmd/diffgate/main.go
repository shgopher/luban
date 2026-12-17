package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type hunk struct {
	file       string
	start, end int
}

func atoiHead(s string) int {
	if i := strings.Index(s, "."); i >= 0 {
		s = s[:i]
	}
	n, _ := strconv.Atoi(s)
	return n
}

func parseDiff(path string) ([]hunk, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var hs []hunk
	file := ""
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "+++ b/") {
			file = strings.TrimPrefix(line, "+++ b/")
			continue
		}
		if !strings.HasPrefix(line, "@@ ") || file == "" || !strings.HasSuffix(file, ".go") {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 3 {
			continue
		}
		plus := strings.TrimPrefix(f[2], "+")
		head := plus
		cnt := 1
		if i := strings.Index(plus, ","); i >= 0 {
			head = plus[:i]
			cnt, _ = strconv.Atoi(plus[i+1:])
		}
		if cnt == 0 {
			continue
		}
		start := atoiHead(head)
		end := start + cnt - 1
		hs = append(hs, hunk{file, start, end})
	}
	return hs, nil
}

func main() {
	profile := flag.String("profile", "cover.out", "go test -coverprofile 产物")
	diffPath := flag.String("diff", "diff.patch", "git diff -U0 产物")
	prefix := flag.String("prefix", "", "coverprofile 路径前缀，需与模块路径对应")
	min := flag.Float64("min", 80, "新增语句覆盖率下限")
	reportOnly := flag.Bool("report-only", false, "只报告，不返回失败码")
	flag.Parse()

	hs, err := parseDiff(*diffPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	f, err := os.Open(*profile)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	defer f.Close()

	var covered, total int
	files := map[string][2]int{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "mode:") {
			continue
		}
		colon := strings.LastIndex(line, ":")
		if colon < 0 {
			continue
		}
		f := strings.TrimPrefix(line[:colon], *prefix)
		fields := strings.Fields(line[colon+1:])
		if len(fields) != 3 {
			continue
		}
		loc := strings.Split(fields[0], ",")
		start, end := atoiHead(loc[0]), atoiHead(loc[len(loc)-1])
		touched := false
		for _, h := range hs {
			if h.file == f && h.end >= start && h.start <= end {
				touched = true
				break
			}
		}
		if !touched {
			continue
		}
		n, e1 := strconv.Atoi(fields[1])
		c, e2 := strconv.Atoi(fields[2])
		if e1 != nil || e2 != nil {
			continue
		}
		v := files[f]
		v[1] += n
		total += n
		if c > 0 {
			v[0] += n
			covered += n
		}
		files[f] = v
	}
	fmt.Printf("diff hunks: %d\n", len(hs))
	if total == 0 {
		fmt.Println("gate: FAIL (0 matched statements; diff/coverprofile 对不上，按失败处理)")
		if *reportOnly {
			os.Exit(0)
		}
		os.Exit(1)
	}
	for _, name := range []string{"pricing.go", "discount.go"} {
		if v, ok := files[name]; ok {
			fmt.Printf("%-16s %5.1f%% (%d/%d)\n", name, float64(v[0])/float64(v[1])*100, v[0], v[1])
		}
	}
	pct := float64(covered) / float64(total) * 100
	fmt.Printf("NEW  %.1f%% (%d/%d)\n", pct, covered, total)
	if pct < *min {
		fmt.Printf("gate: FAIL (%.1f%% < %.0f%%)\n", pct, *min)
		if *reportOnly {
			os.Exit(0)
		}
		os.Exit(1)
	}
	fmt.Printf("gate: PASS (>= %.0f%%)\n", *min)
}
