package main

import (
	"bytes"
	"flag"
	"fmt"
	"math"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

var hunkHead = regexp.MustCompile(`^@@ -\d+(?:,(\d+))? \+\d+(?:,(\d+))? @@`)

type hunk struct{ del, add int }

func part(s string) int {
	if s == "" {
		return 1 // git diff 省略 ",行数" 时表示 1 行
	}
	n, _ := strconv.Atoi(s)
	return n
}

func hunks(diff string) []hunk {
	var out []hunk
	for _, ln := range strings.Split(diff, "\n") {
		m := hunkHead.FindStringSubmatch(ln)
		if m == nil {
			continue
		}
		out = append(out, hunk{part(m[1]), part(m[2])})
	}
	return out
}

func score(diff string) (int, float64, float64) {
	hs := hunks(diff)
	var lines, sum float64
	for _, h := range hs {
		n := float64(h.del)
		if h.add > h.del { // 替换算 1 行：取增删较大值
			n = float64(h.add)
		}
		lines += n
		sum += math.Log2(n + 1)
	}
	return len(hs), lines, sum
}

func git(repo string, args ...string) []byte {
	cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		fmt.Fprintln(os.Stderr, "git 失败:", strings.TrimSpace(stderr.String()))
		os.Exit(1)
	}
	return out
}

func short(rev string) string {
	if len(rev) > 7 {
		return rev[:7]
	}
	return rev
}

func main() {
	repo := flag.String("repo", ".", "Git 仓库路径（裸仓库也可以）")
	oldRev := flag.String("old", "", "旧提交（pre-receive 传来的 old）")
	newRev := flag.String("new", "HEAD", "新提交（pre-receive 传来的 new）")
	path := flag.String("path", "core", "核心系统所在目录")
	mode := flag.String("mode", "warn", "warn=只打印；block=超过阈值返回 2")
	threshold := flag.Float64("threshold", 5.0, "block 模式的阈值")
	flag.Parse()

	if *oldRev == "" {
		fmt.Fprintln(os.Stderr, "缺少 -old 参数")
		os.Exit(1)
	}
	diff := git(*repo, "diff", "-U0", *oldRev, *newRev, "--", *path)
	subject := strings.TrimSpace(string(git(*repo, "log", "-1", "--format=%s", *newRev)))
	places, lines, sum := score(string(diff))
	fmt.Printf("%s | %s..%s | 处数=%d 修改行=%.0f 伤害值=%.2f | 阈值=%.1f 模式=%s\n",
		subject, short(*oldRev), short(*newRev), places, lines, sum, *threshold, *mode)
	if *mode == "block" && sum > *threshold {
		fmt.Fprintf(os.Stderr, "拒绝推送：伤害值 %.2f 超过阈值 %.1f（改回 warn 或把改动拆小）\n", sum, *threshold)
		os.Exit(2)
	}
}
