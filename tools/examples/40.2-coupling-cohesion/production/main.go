// 从 git 提交历史导出的 commits.tsv 里数「总是一起改」的文件对。
// 每行是一个 commit；字段是这次改动的文件路径，用制表符分隔。
//
// 用法：go run ./production -in raw/sample.tsv -max-files 0
//      go run ./production -in raw/sample.tsv -max-files 10
//      go run ./production -in raw/batch.tsv -max-files 0   （看批量提交怎么毁掉信号）
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
)

type pair struct{ a, b string }

type stats struct {
	pairs       map[pair]int
	changed     map[string]int
	commits     int // 计入的提交数
	skippedBig  int // 因文件数超过 maxFiles 被剔除的提交
	skippedOne  int // 单文件提交（不产生文件对）
}

// load 读一份提交列表，一次提交里的文件两两配对计数。
// maxFiles > 0 时，文件数超过它的提交整条丢弃——一次 git add . 能把几十个
// 无关文件两两连起来，留在样本里只会造出假耦合。
func load(path string, maxFiles int) (stats, error) {
	s := stats{pairs: map[pair]int{}, changed: map[string]int{}}
	f, err := os.Open(path)
	if err != nil {
		return s, err
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 4096), 4*1024*1024) // 大批量提交一行可能很长
	for sc.Scan() {
		fields := strings.FieldsFunc(sc.Text(), func(r rune) bool { return r == '\t' || r == ' ' })
		if maxFiles > 0 && len(fields) > maxFiles {
			s.skippedBig++
			continue
		}
		if len(fields) < 2 {
			s.skippedOne++
			continue
		}
		s.commits++
		// 先按文件名去重：同一个文件在一次提交里被列两次不应算成两个节点。
		seen := map[string]bool{}
		var files []string
		for _, name := range fields {
			if !seen[name] {
				seen[name] = true
				files = append(files, name)
			}
		}
		sort.Strings(files) // 固定 (a,b) 方向，避免 a→b 与 b→a 被当成两对
		for _, name := range files {
			s.changed[name]++
		}
		for i := 0; i < len(files); i++ {
			for j := i + 1; j < len(files); j++ {
				s.pairs[pair{files[i], files[j]}]++
			}
		}
	}
	return s, sc.Err()
}

type row struct {
	pair           pair
	n              int
	support        float64
	confAB, confBA float64
}

func report(s stats, minN int, top int) {
	fmt.Printf("计入 %d 次提交；跳过单文件 %d 次、超大批量 %d 次\n",
		s.commits, s.skippedOne, s.skippedBig)

	var rows []row
	for p, n := range s.pairs {
		if n < minN {
			continue
		}
		rows = append(rows, row{
			pair:    p,
			n:       n,
			support: float64(n) / float64(s.commits),
			confAB:  float64(n) / float64(s.changed[p.a]),
			confBA:  float64(n) / float64(s.changed[p.b]),
		})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].n != rows[j].n {
			return rows[i].n > rows[j].n
		}
		return rows[i].pair.a < rows[j].pair.a
	})

	fmt.Printf("文件对 %d 个，同改 >= %d 次的有 %d 个\n", len(s.pairs), minN, len(rows))
	fmt.Printf("%-28s %3s %8s %8s %8s\n", "文件对", "n", "support", "conf→", "conf←")
	for i, r := range rows {
		if i >= top {
			break
		}
		fmt.Printf("%-28s %3d %8.3f %8.2f %8.2f\n",
			base(r.pair.a)+" <-> "+base(r.pair.b), r.n, r.support, r.confAB, r.confBA)
	}
}

func base(path string) string {
	if i := strings.LastIndexAny(path, "/\\"); i >= 0 {
		return path[i+1:]
	}
	return path
}

func main() {
	in := flag.String("in", "raw/sample.tsv", "提交列表")
	maxFiles := flag.Int("max-files", 0, "文件数超过此值的提交整条剔除；0 表示不剔除")
	minN := flag.Int("min-n", 2, "只显示同改次数 >= 此值的文件对")
	top := flag.Int("top", 8, "最多显示几对")
	flag.Parse()

	s, err := load(*in, *maxFiles)
	if err != nil {
		fmt.Fprintln(os.Stderr, "读提交列表失败:", err)
		os.Exit(1)
	}
	report(s, *minN, *top)
}
