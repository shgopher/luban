package main

// 生产版：用真实 git（不是内存仿真）把「分支策略」的三件事跑出来。
//  1) 合成仓库里，分支挂 D 天后合并，用 git merge-tree 数出真实冲突文件数（退出码 1 = 有冲突）。
//  2) CI 冲突预判：merge-tree 不碰工作区、不产生合并提交，只看退出码。
//  3) 可退：git revert 撤销一次合并，历史可回。
// 所有命令经 os/exec 真正执行，打印的是 git 的回显与真实退出码。

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var stageRe = regexp.MustCompile(`^\d+ [0-9a-f]{40} [123]\t(.+)$`)

type checkpoint struct {
	day       int
	hotspots  []string // 到这一天主干累计改过的热点文件
	fillers   []string // 到这一天主干累计改过的非热点文件
}

func git(dir string, args ...string) (string, int) {
	c := exec.Command("git", args...)
	c.Dir = dir
	c.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@e.com",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@e.com",
		"GIT_AUTHOR_DATE=2026-01-01T00:00:00+00:00", "GIT_COMMITTER_DATE=2026-01-01T00:00:00+00:00")
	b, err := c.CombinedOutput()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			return fmt.Sprintf("exec error: %v", err), -1
		}
	}
	return strings.TrimRight(string(b), "\n"), code
}

func writeFile(dir, name, content string) {
	os.WriteFile(filepath.Join(dir, name), []byte(content), 0644)
}

func main() {
	root, err := os.MkdirTemp("", "luban51-prod-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(root)

	git(root, "init", "-q", "-b", "main")
	git(root, "config", "user.email", "t@e.com")
	git(root, "config", "user.name", "t")

	// 基线：6 个热点文件 + 6 个普通文件。
	hot := []string{"hot1.txt", "hot2.txt", "hot3.txt", "hot4.txt", "hot5.txt", "hot6.txt"}
	fill := []string{"filler1.txt", "filler2.txt", "filler3.txt", "filler4.txt", "filler5.txt", "filler6.txt"}
	for _, f := range append(append([]string{}, hot...), fill...) {
		writeFile(root, f, "base\n")
	}
	git(root, "add", "-A")
	git(root, "commit", "-qm", "base: 12 files")

	// 功能分支：固定改 6 个热点文件。
	git(root, "checkout", "-qb", "feature")
	for _, f := range hot {
		writeFile(root, f, "feature line for "+f+"\n")
	}
	git(root, "add", "-A")
	git(root, "commit", "-qm", "feature: touch 6 hotspots")
	git(root, "checkout", "-q", "main")

	// 主干按天推进；到某一天累计改动的热点数正好是 0/1/1/2/2/6。
	// 每天提交里热点文件写 main 的内容，普通文件随机写（不影响冲突）。
	addHotAtDay := map[int][]string{
		1: {}, 2: {"hot1.txt"}, 3: {}, 5: {"hot2.txt"}, 10: {},
		20: {"hot3.txt", "hot4.txt", "hot5.txt", "hot6.txt"},
	}
	addFillAtDay := map[int][]string{
		1: {"filler1.txt"}, 2: {}, 3: {"filler2.txt"},
		5: {}, 10: {"filler3.txt"}, 20: {"filler4.txt", "filler5.txt"},
	}
	days := []int{1, 2, 3, 5, 10, 20}
	for _, d := range days {
		for _, f := range addHotAtDay[d] {
			writeFile(root, f, fmt.Sprintf("main day %d: %s\n", d, f))
		}
		for _, f := range addFillAtDay[d] {
			writeFile(root, f, fmt.Sprintf("main day %d: %s\n", d, f))
		}
		git(root, "add", "-A")
		git(root, "commit", "-qm", fmt.Sprintf("main day %d", d))
		git(root, "tag", fmt.Sprintf("d%d", d))
	}

	fmt.Println("== experiment: merge feature into main@dayD via git merge-tree ==")
	fmt.Println("dayD  main-hot-files  conflict-files  merge-tree-exit")
	rows := []string{}
	cumHot := 0
	for _, d := range days {
		cumHot += len(addHotAtDay[d])
		out, code := git(root, "merge-tree", "--write-tree", fmt.Sprintf("d%d", d), "feature")
		unique := map[string]bool{}
		for _, line := range strings.Split(out, "\n") {
			if m := stageRe.FindStringSubmatch(line); m != nil {
				unique[m[1]] = true
			}
		}
		keys := make([]string, 0, len(unique))
		for k := range unique {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		rows = append(rows, fmt.Sprintf("%4d  %2d             %2d              %d", d, cumHot, len(unique), code))
	}
	for _, r := range rows {
		fmt.Println(r)
	}

	// CI 冲突预判：在 d20 的树上预判，退出码就是门禁。
	fmt.Println()
	fmt.Println("== CI gate: merge-tree never touches worktree / never commits ==")
	before, _ := git(root, "status", "--porcelain")
	out, code := git(root, "merge-tree", "--write-tree", "d20", "feature")
	after, _ := git(root, "status", "--porcelain")
	firstLine := ""
	if strings.Contains(out, "\n") {
		firstLine = strings.SplitN(out, "\n", 2)[0]
	} else {
		firstLine = out
	}
	fmt.Printf("merge-tree d20 feature -> exit=%d, first-line(tree)=%s\n", code, firstLine)
	fmt.Printf("worktree status before=[%s] after=[%s] (both empty => no side effect)\n", before, after)

	// 真正合一次（d1，零冲突），再用 revert 退回。
	fmt.Println()
	fmt.Println("== rollback: merge (fast-forward-able, no conflict) then git revert ==")
	git(root, "checkout", "-q", "-b", "gate-demo", "d1")
	mout, mcode := git(root, "merge", "--no-ff", "-m", "merge feature for demo", "feature")
	fmt.Printf("git merge feature -> exit=%d, %s\n", mcode, firstLineOf(mout))
	headBefore, _ := git(root, "rev-parse", "--short", "HEAD")
	rout, rcode := git(root, "revert", "-m", "1", "HEAD")
	fmt.Printf("git revert -m 1 HEAD -> exit=%d, %s\n", rcode, firstLineOf(rout))
	headAfter, _ := git(root, "rev-parse", "--short", "HEAD")
	fmt.Printf("HEAD %s -> %s (two different commits: history keeps both, rollback is a new commit)\n", headBefore, headAfter)
}

func firstLineOf(s string) string {
	if s == "" {
		return "(no output)"
	}
	return strings.SplitN(s, "\n", 2)[0]
}
