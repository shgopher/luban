// 生产版：按目录 / 上下文读取禁用词配置，扫真实 .go 文件，命中即非零退出，
// 供 CI 在提交时拦截漂移；-dry-run 只报告不拦截，用作灰度与回滚。
// 跑法：go run . -dir fixture -config terms.json
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

type scope struct {
	Path      string            `json:"path"`
	Canonical map[string]string `json:"canonical"`
	Banned    map[string]string `json:"banned"`
}

type config struct {
	Scopes []scope `json:"scopes"`
}

type ruleSet struct {
	canonical map[string]string
	banned    map[string]string // 规范化后的别名 -> 规范术语
}

type hit struct {
	file, who, target string
	line, count       int
}

var identRe = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)

func norm(id string) string {
	var b strings.Builder
	for _, r := range id {
		if unicode.IsLetter(r) {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

func words(id string) []string {
	var out []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			out = append(out, cur.String())
			cur.Reset()
		}
	}
	for i, r := range id {
		switch {
		case r == '_' || unicode.IsDigit(r):
			flush()
		case unicode.IsUpper(r):
			if i > 0 {
				flush()
			}
			cur.WriteRune(unicode.ToLower(r))
		default:
			cur.WriteRune(r)
		}
	}
	flush()
	return out
}

func compile(s scope) *ruleSet {
	r := &ruleSet{canonical: s.Canonical, banned: map[string]string{}}
	for k, v := range s.Banned {
		r.banned[norm(k)] = v
	}
	return r
}

func (r *ruleSet) match(id string) string {
	if t, ok := r.banned[norm(id)]; ok {
		return t
	}
	for _, w := range words(id) {
		if len(w) >= 3 {
			if t, ok := r.banned[w]; ok {
				return t
			}
		}
	}
	return ""
}

// chooseScope：未指定 -scope 时取相对路径最长匹配的上下文；没有覆盖的文件直接跳过。
func chooseScope(rel, forced string, scopes []scope) (scope, bool) {
	if forced != "" {
		for _, s := range scopes {
			if s.Path == forced {
				return s, true
			}
		}
		return scope{}, false
	}
	best, found := scope{}, false
	for _, s := range scopes {
		if rel == s.Path || strings.HasPrefix(rel, s.Path+"/") {
			if !found || len(s.Path) > len(best.Path) {
				best, found = s, true
			}
		}
	}
	return best, found
}

func scanFile(path, rel string, r *ruleSet) ([]hit, int) {
	data, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "term-lint: 读文件失败 %s: %v\n", rel, err)
		os.Exit(2)
	}
	var out []hit
	idx := map[string]int{}
	counts := map[string]int{}
	total := 0
	for ln, line := range strings.Split(string(data), "\n") {
		for _, id := range identRe.FindAllString(line, -1) {
			target := r.match(id)
			if target == "" {
				continue
			}
			total++
			counts[id]++
			if _, ok := idx[id]; ok {
				continue
			}
			idx[id] = len(out)
			out = append(out, hit{file: rel, who: id, target: target, line: ln + 1})
		}
	}
	for i := range out {
		out[i].count = counts[out[i].who]
	}
	return out, total
}

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "term-lint: "+format+"\n", args...)
	os.Exit(2)
}

func main() {
	dir := flag.String("dir", ".", "要扫描的根目录")
	cfgPath := flag.String("config", "terms.json", "禁用词配置（JSON）")
	forced := flag.String("scope", "", "强制使用某个上下文；留空则按文件路径自动选")
	dryRun := flag.Bool("dry-run", false, "只报告不拦截，退出码始终为 0")
	flag.Parse()

	stat, err := os.Stat(*dir)
	if err != nil || !stat.IsDir() {
		fail("目录不存在或不是目录: %s", *dir)
	}
	data, err := os.ReadFile(*cfgPath)
	if err != nil {
		fail("读取配置失败: %v", err)
	}
	var cfg config
	if err := json.Unmarshal(data, &cfg); err != nil {
		fail("配置不是合法 JSON: %v", err)
	}
	if len(cfg.Scopes) == 0 {
		fail("配置里没有 scopes，规则为空不能冒充通过")
	}
	if *forced != "" {
		if _, ok := chooseScope("", *forced, cfg.Scopes); !ok {
			fail("配置里没有这个 scope: %s", *forced)
		}
	}

	rules := map[string]*ruleSet{}
	for _, s := range cfg.Scopes {
		rules[s.Path] = compile(s)
	}
	var found []hit
	total := 0
	skipped := 0
	err = filepath.WalkDir(*dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "vendor", "testdata":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".go") {
			return nil
		}
		rel, err := filepath.Rel(*dir, path)
		if err != nil {
			return err
		}
		s, ok := chooseScope(rel, *forced, cfg.Scopes)
		if !ok {
			skipped++
			return nil
		}
		hits, n := scanFile(path, rel, rules[s.Path])
		found = append(found, hits...)
		total += n
		return nil
	})
	if err != nil {
		fail("遍历目录失败: %v", err)
	}
	sort.Slice(found, func(i, j int) bool {
		if found[i].file != found[j].file {
			return found[i].file < found[j].file
		}
		return found[i].line < found[j].line
	})

	mode := "按文件路径选上下文"
	if *forced != "" {
		mode = "强制上下文 " + *forced
	}
	fmt.Println("=== 术语巡检（生产版）：扫真实 Go 文件 ===")
	fmt.Printf("配置：%s · 规则作用域：%s · 未覆盖文件：%d\n", *cfgPath, mode, skipped)
	fmt.Printf("%-32s %-18s %-12s %-4s %s\n", "文件:行", "标识符", "规范术语", "出现", "含义")
	concepts := map[string]bool{}
	for _, h := range found {
		concepts[h.target] = true
		fmt.Printf("%-32s %-18s %-12s %-4d %s\n",
			h.file+":"+fmt.Sprint(h.line), h.who, h.target, h.count, rules[targetScope(h.target, rules)].canonical[h.target])
	}
	fmt.Printf("\n违规名字 %d 个，共出现 %d 次，涉及 %d 个概念\n", len(found), total, len(concepts))
	if len(found) > 0 && !*dryRun {
		fmt.Println("结论：拦截本次提交（退出码 1）；确需放行先用 -dry-run 观察或修配置")
		os.Exit(1)
	}
	if len(found) > 0 {
		fmt.Println("结论：dry-run 只报告，不拦截（退出码 0）")
		return
	}
	fmt.Println("结论：干净（退出码 0）")
}

// targetScope 只为打印“含义”服务：同一规范术语在第一个声明它的作用域里查中文名。
func targetScope(target string, rules map[string]*ruleSet) string {
	for path, r := range rules {
		if _, ok := r.canonical[target]; ok {
			return path
		}
	}
	return ""
}
