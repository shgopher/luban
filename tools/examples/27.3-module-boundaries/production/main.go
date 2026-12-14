// 生产版：CI 里真正跑的规则门禁。配置/基线外置，dry-run 不阻断，缺配置退出 2。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type Rules struct {
	Prefix         string              `json:"modulePrefix"`
	ForbidInternal bool                `json:"forbidInternalCross"`
	Tables         map[string][]string `json:"forbidTables"`
	MaxFanIn       int                 `json:"maxFanIn"`
}

type Violation struct {
	ID, Kind, Where, Detail string
}

func main() {
	root := flag.String("root", "fixture/bad", "源码根目录")
	rulesPath := flag.String("rules", "rules.json", "规则 JSON")
	baselinePath := flag.String("baseline", "", "冻结违规 ID 的 JSON 数组")
	dry := flag.Bool("dry-run", false, "只打印判定，不返回失败码")
	flag.Parse()

	rules, err := loadRules(*rulesPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "rules:", err)
		os.Exit(2)
	}
	frozen := map[string]bool{}
	if *baselinePath != "" {
		b, err := loadBaseline(*baselinePath)
		if err != nil {
			fmt.Fprintln(os.Stderr, "baseline:", err)
			os.Exit(2)
		}
		for _, id := range b {
			frozen[id] = true
		}
	}

	vs, files, fan, err := scan(*root, rules)
	if err != nil {
		fmt.Fprintln(os.Stderr, "scan:", err)
		os.Exit(2)
	}
	sort.Slice(vs, func(i, j int) bool { return vs[i].ID < vs[j].ID })

	fmt.Printf("规则: prefix=%s maxFanIn=%d\n", rules.Prefix, rules.MaxFanIn)
	fmt.Printf("扫描: %s（%d 文件）\n", *root, files)
	fmt.Printf("违规 %d 处，冻结 %d 处，新增 %d 处\n", len(vs), countFrozen(vs, frozen), countNew(vs, frozen))
	for _, v := range vs {
		tag := "NEW"
		if frozen[v.ID] {
			tag = "FROZEN"
		}
		fmt.Printf("  %-6s %-13s %-28s %s\n", tag, v.Kind, v.Where, v.Detail)
	}
	top, n := highest(fan)
	fmt.Printf("扇入最高: %s=%d（阈值 %d）\n", top, n, rules.MaxFanIn)

	newCount := countNew(vs, frozen)
	if newCount == 0 {
		fmt.Println("判定: PASS")
		return
	}
	if *dry {
		fmt.Printf("判定: WOULD-FAIL（新增 %d 处，dry-run 未阻断）\n", newCount)
		return
	}
	fmt.Printf("判定: FAIL（新增 %d 处）\n", newCount)
	os.Exit(1)
}

func loadRules(path string) (Rules, error) {
	var r Rules
	b, err := os.ReadFile(path)
	if err != nil {
		return r, err
	}
	err = json.Unmarshal(b, &r)
	if r.Prefix == "" || r.MaxFanIn <= 0 {
		return r, fmt.Errorf("prefix 或 maxFanIn 缺失")
	}
	return r, err
}

func loadBaseline(path string) ([]string, error) {
	var b []string
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	err = json.Unmarshal(data, &b)
	return b, err
}

func scan(root string, rules Rules) ([]Violation, int, map[string]int, error) {
	vs := []Violation{}
	fan := map[string]int{}
	deps := map[string]map[string]bool{}
	files := 0

	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		ext := filepath.Ext(path)
		if ext != ".go" && ext != ".sql" {
			return nil
		}
		files++
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		mod := strings.Split(rel, "/")[0]
		if deps[mod] == nil {
			deps[mod] = map[string]bool{}
		}

		if ext == ".go" {
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			for _, imp := range f.Imports {
				raw, err := strconv.Unquote(imp.Path.Value)
				if err != nil || !strings.HasPrefix(raw, rules.Prefix) {
					continue
				}
				dep := strings.TrimPrefix(raw, rules.Prefix)
				deps[mod][dep] = true
				fan[dep]++
				isInternal := dep == "internal" || strings.Contains(dep, "/internal/") || strings.HasSuffix(dep, "/internal")
				if rules.ForbidInternal && isInternal && strings.Split(dep, "/")[0] != mod {
					line := fset.Position(imp.Pos()).Line
					where := fmt.Sprintf("%s:%d", rel, line)
					vs = append(vs, Violation{"internal|" + where + "|" + dep, "internal", where, mod + " -> " + dep})
				}
			}
		}

		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(body), "\n") {
			for owner, tables := range rules.Tables {
				if owner == mod {
					continue
				}
				for _, table := range tables {
					if strings.Contains(line, table) {
						where := fmt.Sprintf("%s:%d", rel, i+1)
						vs = append(vs, Violation{"shared-table|" + where + "|" + table, "shared-table", where, mod + " 用了 " + owner + " 的表 " + table})
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		return vs, files, fan, err
	}

	mods := make([]string, 0, len(deps))
	for m := range deps {
		mods = append(mods, m)
	}
	sort.Strings(mods)
	for _, a := range mods {
		for _, b := range sortedKeys(deps[a]) {
			head := strings.Split(b, "/")[0]
			if a < head && deps[head][a] {
				id := "cycle|" + a + "<->" + head
				vs = append(vs, Violation{id, "cycle", a + " <-> " + head, "模块级 import 环"})
			}
		}
	}
	for dep, n := range fan {
		if n > rules.MaxFanIn {
			id := "fan-in|" + dep
			vs = append(vs, Violation{id, "fan-in", dep, fmt.Sprintf("扇入 %d 超过阈值 %d", n, rules.MaxFanIn)})
		}
	}
	return vs, files, fan, nil
}

func sortedKeys(m map[string]bool) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func countFrozen(vs []Violation, frozen map[string]bool) int {
	n := 0
	for _, v := range vs {
		if frozen[v.ID] {
			n++
		}
	}
	return n
}

func countNew(vs []Violation, frozen map[string]bool) int { return len(vs) - countFrozen(vs, frozen) }

func highest(fan map[string]int) (string, int) {
	top, n := "", 0
	for k, v := range fan {
		if v > n || (v == n && k < top) {
			top, n = k, v
		}
	}
	return top, n
}
