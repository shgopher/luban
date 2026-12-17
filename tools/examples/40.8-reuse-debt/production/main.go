// 生产版度量：用真实 git 历史算作者分布、bus factor 与热点文件变更次数。
// 只读分析，不修改仓库；用法：go run . <repo-path>
package main

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
)

type commit struct {
	author string
	date   string
	added  int
	del    int
	files  []string
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("用法: go run . <repo-path>")
		os.Exit(2)
	}
	repo := os.Args[1]
	cmd := exec.Command("git", "-C", repo, "log", "--numstat", "--format=COMMIT|%an|%ad", "--date=short")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		fmt.Printf("ERR git log failed: %v %s\n", err, strings.TrimSpace(stderr.String()))
		os.Exit(1)
	}
	var commits []commit
	var cur *commit
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "COMMIT|") {
			p := strings.Split(line, "|")
			commits = append(commits, commit{author: p[1], date: p[2]})
			cur = &commits[len(commits)-1]
			continue
		}
		if cur == nil || strings.TrimSpace(line) == "" {
			continue
		}
		p := strings.Split(line, "\t")
		if len(p) != 3 {
			continue
		}
		add, _ := strconv.Atoi(p[0])
		del, _ := strconv.Atoi(p[1])
		cur.added += add
		cur.del += del
		cur.files = append(cur.files, p[2])
	}
	if len(commits) == 0 {
		fmt.Println("ERR no commits found")
		os.Exit(1)
	}
	authors := map[string]int{}
	files := map[string]int{}
	totalAdded, totalDel := 0, 0
	for _, c := range commits {
		authors[c.author]++
		totalAdded += c.added
		totalDel += c.del
		for _, f := range c.files {
			files[f]++
		}
	}
	fmt.Printf("repo=%s commits=%d added=%d deleted=%d\n", repo, len(commits), totalAdded, totalDel)
	type kv struct{ k string; v int }
	var as []kv
	for k, v := range authors { as = append(as, kv{k, v}) }
	sort.Slice(as, func(i, j int) bool { return as[i].v > as[j].v })
	for _, a := range as {
		fmt.Printf("author=%s commits=%d share=%.0f%%\n", a.k, a.v, float64(a.v)*100/float64(len(commits)))
	}
	need := 0
	acc := 0
	for _, a := range as {
		need++
		acc += a.v
		if float64(acc)/float64(len(commits)) >= 0.8 {
			break
		}
	}
	fmt.Printf("bus_factor=%d（覆盖 80%% 提交所需作者数）\n", need)
	var fs []kv
	for k, v := range files { fs = append(fs, kv{k, v}) }
	sort.Slice(fs, func(i, j int) bool { return fs[i].v > fs[j].v })
	fmt.Println("hot_files:")
	for i, f := range fs {
		if i >= 3 { break }
		fmt.Printf("  %s changes=%d\n", f.k, f.v)
	}
	if len(commits) < 5 {
		fmt.Println("WARN history_short=true（浅克隆或新仓库，结论可能失真）")
	}
}
