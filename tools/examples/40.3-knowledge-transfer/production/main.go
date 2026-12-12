// 生产版：从真实 git 历史里量知识集中度，不需要任何人手工填表。
// 用法：go run . <仓库路径> [路径前缀]
//   <仓库路径>  例如 /path/to/luban
//   [路径前缀]  可选，只看某个子目录，例如 v2/
// 只读：整个程序只执行 git log，不写仓库任何文件。
package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
)

type mod struct {
	name  string
	owner map[string]float64
}

// runGit 执行 git log，把「提交者 + 每个文件的增删行」读出来。
func runGit(repo, prefix string) ([]mod, error) {
	// core.quotepath=false 让中文路径不被转义成 \350 这种八进制
	args := []string{"-C", repo, "-c", "core.quotepath=false", "log",
		"--numstat", "--format=__C__|%an"}
	if prefix != "" {
		args = append(args, "--", prefix)
	}
	cmd := exec.Command("git", args...)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	// 把 git 自己的报错（比如“不是 git 仓库”）接到 stderr，别吞掉
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}

	mods := map[string]*mod{}
	author := ""
	sc := bufio.NewScanner(out)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "__C__|") {
			author = strings.TrimPrefix(line, "__C__|")
			continue
		}
		// numstat 行形如： 41\t1\tpath/to/file
		// 二进制文件是 -\t-\tpath，没有行数，跳过。
		f := strings.SplitN(line, "\t", 3)
		if len(f) != 3 || f[0] == "-" || f[1] == "-" || author == "" {
			continue
		}
		add, e1 := strconv.ParseFloat(f[0], 64)
		del, e2 := strconv.ParseFloat(f[1], 64)
		if e1 != nil || e2 != nil {
			continue
		}
		path := f[2]
		// 模块 = 第一级目录，作为模块边界的代理
		segs := strings.Split(path, "/")
		mname := segs[0]
		if len(segs) > 1 && (mname == "v2" || mname == "tools") {
			mname = mname + "/" + segs[1]
		}
		m := mods[mname]
		if m == nil {
			m = &mod{name: mname, owner: map[string]float64{}}
			mods[mname] = m
		}
		m.owner[author] += add + del
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if err := cmd.Wait(); err != nil {
		return nil, err
	}

	list := make([]mod, 0, len(mods))
	skipped := 0
	for _, m := range mods {
		// 只有二进制文件（numstat 全是 -）的模块总行数为 0，份额会算出 NaN。跳过并计数。
		if m.total() == 0 {
			skipped++
			continue
		}
		list = append(list, *m)
	}
	fmt.Fprintf(os.Stderr, "跳过 %d 个只有二进制文件、无有效行数的模块\n", skipped)
	sort.Slice(list, func(i, j int) bool { return list[i].name < list[j].name })
	return list, nil
}

func (m mod) total() float64 {
	var s float64
	for _, v := range m.owner {
		s += v
	}
	return s
}

func (m mod) shares() map[string]float64 {
	out := map[string]float64{}
	t := m.total()
	for k, v := range m.owner {
		out[k] = v / t
	}
	return out
}

func (m mod) top() (string, float64) {
	best, bv := "", 0.0
	for k, v := range m.shares() {
		if v > bv {
			best, bv = k, v
		}
	}
	return best, bv
}

func (m mod) hhi() float64 {
	var h float64
	for _, s := range m.shares() {
		h += s * s
	}
	return h
}

func (m mod) maintainableWithout(gone map[string]bool) bool {
	for k, s := range m.shares() {
		if !gone[k] && s >= 0.10 {
			return true
		}
	}
	return false
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("用法：go run . <仓库路径> [路径前缀]")
		os.Exit(2)
	}
	repo, prefix := os.Args[1], ""
	if len(os.Args) > 2 {
		prefix = os.Args[2]
	}
	mods, err := runGit(repo, prefix)
	if err != nil {
		fmt.Fprintf(os.Stderr, "git log 失败：%v\n", err)
		os.Exit(1)
	}
	fmt.Printf("仓库：%s  前缀：%q  模块数：%d\n", repo, prefix, len(mods))
	fmt.Println("\n【一】每个模块的第一贡献者占比与 HHI（代理 = 增删行数）")
	fmt.Printf("%-28s %10s %-10s %8s %8s\n", "模块", "增删行", "第一人", "占比", "HHI")
	for _, m := range mods {
		n, s := m.top()
		fmt.Printf("%-28s %10.0f %-10s %7.1f%% %8.2f\n", m.name, m.total(), n, s*100, m.hhi())
	}

	global := map[string]float64{}
	for _, m := range mods {
		for k, v := range m.owner {
			global[k] += v
		}
	}
	type kv struct {
		k string
		v float64
	}
	var people []kv
	for k, v := range global {
		people = append(people, kv{k, v})
	}
	sort.Slice(people, func(i, j int) bool { return people[i].v > people[j].v })

	fmt.Println("\n【二】抽掉贡献最大的前 k 人，还剩几个模块有人能维护")
	gone := map[string]bool{}
	for k := 1; k <= 3 && k <= len(people); k++ {
		gone[people[k-1].k] = true
		alive := 0
		for _, m := range mods {
			if m.maintainableWithout(gone) {
				alive++
			}
		}
		fmt.Printf("抽掉 %d 人（%s）：剩 %d/%d 可维护\n", k, strings.Join(keysOf(gone), ","), alive, len(mods))
	}

	fmt.Println("\n【三】单点模块（第一人占比 ≥ 80%）")
	single := 0
	for _, m := range mods {
		if _, s := m.top(); s >= 0.80 {
			single++
		}
	}
	fmt.Printf("单点模块 %d/%d 个\n", single, len(mods))
}

func keysOf(m map[string]bool) []string {
	out := []string{}
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
