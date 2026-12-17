package main

// 发布门禁：读提交账本与 tag 列表，按 Conventional Commits 算下一个版本、生成 changelog。
// 默认只读（dry-run）；-apply 才写 CHANGELOG.md；-rollback 从备份恢复。

import (
	"crypto/sha256"
	"flag"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
)

type V struct {
	core [3]int
	pre  []string
}

func parse(s string) (V, bool) {
	var v V
	s = strings.TrimPrefix(s, "v")
	s = strings.SplitN(s, "+", 2)[0]
	core, pre, has := strings.Cut(s, "-")
	ps := strings.Split(core, ".")
	if len(ps) != 3 {
		return v, false
	}
	for i, p := range ps {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return v, false
		}
		v.core[i] = n
	}
	if has {
		v.pre = strings.Split(pre, ".")
	}
	return v, true
}

func num(s string) (int, bool) { n, err := strconv.Atoi(s); return n, err == nil }

func less(a, b V) bool {
	for i := 0; i < 3; i++ {
		if a.core[i] != b.core[i] {
			return a.core[i] < b.core[i]
		}
	}
	if len(a.pre) == 0 || len(b.pre) == 0 {
		return len(a.pre) > 0 && len(b.pre) == 0 // 正式版大于任何预发布版
	}
	for i := 0; i < len(a.pre) && i < len(b.pre); i++ {
		an, aok := num(a.pre[i])
		bn, bok := num(b.pre[i])
		switch {
		case aok && bok && an != bn:
			return an < bn
		case aok != bok:
			return aok
		case !aok && a.pre[i] != b.pre[i]:
			return a.pre[i] < b.pre[i]
		}
	}
	return len(a.pre) < len(b.pre)
}

func str(v V) string {
	s := fmt.Sprintf("v%d.%d.%d", v.core[0], v.core[1], v.core[2])
	if len(v.pre) > 0 {
		s += "-" + strings.Join(v.pre, ".")
	}
	return s
}

type commit struct {
	typ, scope, subject, migration string
	bang                          bool
}

var allowed = map[string]bool{"feat": true, "fix": true, "perf": true, "refactor": true, "docs": true, "chore": true, "deprecated": true, "removed": true, "security": true}

var groups = []struct{ key, title string }{
	{"feat", "Added"}, {"fix", "Fixed"}, {"perf", "Changed"}, {"refactor", "Changed"},
	{"deprecated", "Deprecated"}, {"removed", "Removed"}, {"security", "Security"},
}

func sha(p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		return "MISSING"
	}
	return fmt.Sprintf("%x", sha256.Sum256(b))[:12]
}

func die(code int, format string, args ...any) {
	fmt.Printf(format+"\n", args...)
	fmt.Printf("VERDICT=REJECT EXIT=%d\n", code)
	os.Exit(code)
}

func main() {
	commitsPath := flag.String("commits", "fixtures/commits.tsv", "提交账本：type|scope|bang|subject|migration")
	tagsPath := flag.String("tags", "fixtures/tags.txt", "tag 列表，一行一个")
	expect := flag.String("expect", "", "期望的下一个版本，给了就核对")
	trustGitSort := flag.Bool("trust-git-sort", false, "模拟 git --sort=v:refname 的字符串序（用于验伪）")
	apply := flag.Bool("apply", false, "写 CHANGELOG.md（默认只读）")
	rollback := flag.Bool("rollback", false, "从 CHANGELOG.md.bak 恢复")
	flag.Parse()

	out := "CHANGELOG.md"
	if *rollback {
		if _, err := os.Stat(out + ".bak"); err != nil {
			die(5, "ROLLBACK_NO_BACKUP")
		}
		b, _ := os.ReadFile(out + ".bak")
		if len(b) == 0 {
			os.Remove(out) // 首次 apply 前没有文件，回滚就恢复到「没有文件」
			fmt.Println("ROLLBACK=ok REMOVED=1（回到 apply 前没有 CHANGELOG.md 的状态）")
		} else {
			os.WriteFile(out, b, 0644)
			fmt.Printf("ROLLBACK=ok CHANGELOG.sha256_12=%s\n", sha(out))
		}
		fmt.Println("VERDICT=PASS EXIT=0")
		return
	}

	cb, err := os.ReadFile(*commitsPath)
	if err != nil {
		die(5, "MISSING_COMMITS file=%s", *commitsPath)
	}
	tb, err := os.ReadFile(*tagsPath)
	if err != nil {
		die(5, "MISSING_TAGS file=%s", *tagsPath)
	}
	// 编辑器可能在 UTF-8 文件头写 BOM；不剥掉会让第一行被误判成非法提交。
	commitText := strings.TrimPrefix(string(cb), "\ufeff")
	tagText := strings.TrimPrefix(string(tb), "\ufeff")

	var cs []commit
	for i, line := range strings.Split(commitText, "\n") {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "|")
		if len(f) != 5 || !allowed[f[0]] || strings.TrimSpace(f[3]) == "" {
			die(2, "BAD_COMMIT line=%d raw=%s", i+1, line)
		}
		c := commit{typ: f[0], scope: f[1], bang: f[2] == "!", subject: f[3], migration: f[4]}
		if (c.bang || c.migration != "") && c.migration == "" {
			die(3, "BREAKING_NO_MIGRATION line=%d", i+1)
		}
		cs = append(cs, c)
	}

	var tags []string
	for _, line := range strings.Split(tagText, "\n") {
		if s := strings.TrimSpace(line); s != "" {
			tags = append(tags, s)
		}
	}
	if len(tags) == 0 {
		die(5, "NO_TAGS")
	}
	sort.Strings(tags)
	gitTop := tags[len(tags)-1] // 模拟 v:refname 反序取第一条：字符串最大
	best, _ := parse(tags[0])
	for _, t := range tags {
		if v, ok := parse(t); ok && less(best, v) {
			best = v
		}
	}
	base := str(best)
	if *trustGitSort {
		fmt.Printf("TAG_SORT_GIT=%s TAG_SORT_SEMVER=%s\n", gitTop, base)
		if g, ok := parse(gitTop); ok && len(g.pre) > 0 {
			die(3, "TAG_SORT_TRAP 字符串序把预发布版当成最新：%s", gitTop)
		}
	} else {
		fmt.Printf("TAG_SORT_GIT=%s TAG_SORT_SEMVER=%s（按 semver 取正式版）\n", gitTop, base)
	}

	breaking, feat, fix := 0, 0, 0
	for _, c := range cs {
		if c.bang || c.migration != "" {
			breaking++
		}
		switch c.typ {
		case "feat":
			feat++
		case "fix":
			fix++
		}
	}
	fmt.Printf("COMMITS=%d BREAKING=%d FEAT=%d FIX=%d\n", len(cs), breaking, feat, fix)
	if len(cs) == 0 {
		die(7, "NO_RELEASE 没有可发布的提交")
	}
	if breaking > 0 {
		best.core[0]++
		best.core[1], best.core[2] = 0, 0
	} else if feat > 0 {
		best.core[1]++
		best.core[2] = 0
	} else if fix > 0 {
		best.core[2]++
	} else {
		die(7, "NO_RELEASE 只有 docs/chore/refactor：跳过发布")
	}
	next := str(best)
	fmt.Printf("VERSION=%s -> %s\n", base, next)
	if *expect != "" && *expect != next {
		die(4, "EXPECT_MISMATCH expect=%s got=%s", *expect, next)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "## [%s]\n", strings.TrimPrefix(next, "v"))
	for _, g := range groups {
		var items []string
		for _, c := range cs {
			if c.typ != g.key {
				continue
			}
			line := "- " + c.subject
			if c.migration != "" {
				line += "（迁移：" + c.migration + "）"
			}
			items = append(items, line)
		}
		if len(items) > 0 {
			fmt.Fprintf(&b, "\n### %s\n%s\n", g.title, strings.Join(items, "\n"))
		}
	}
	if breaking > 0 {
		var items []string
		for _, c := range cs {
			if c.bang || c.migration != "" {
				items = append(items, "- "+c.subject+"（迁移："+c.migration+"）")
			}
		}
		fmt.Fprintf(&b, "\n### Changed (BREAKING)\n%s\n", strings.Join(items, "\n"))
	}
	if *apply {
		old, _ := os.ReadFile(out) // 首次没有文件时备份为空，回滚据此删回原状
		os.WriteFile(out+".bak", old, 0644)
		b.WriteString("\n")
		os.WriteFile(out, []byte(b.String()), 0644)
		fmt.Printf("APPLY=ok CHANGELOG.sha256_12=%s\n", sha(out))
	} else {
		fmt.Println("DRY_RUN=1 未写文件（-apply 才写）")
	}
	fmt.Print(b.String())
	fmt.Println("VERDICT=PASS EXIT=0")
}
