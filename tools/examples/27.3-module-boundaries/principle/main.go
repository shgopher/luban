// 原理版：把 Go 源码当文本读，建依赖图，查跨模块 internal、模块级环与扇入。
// 不做类型检查，所以能读「故意写坏」的夹具；真正的编译错误由生产版 go build 给出。
package main

import (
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

const prefix = "example.com/app27/"

func main() {
	root := flag.String("root", "../fixture/bad", "要扫描的源码目录")
	flag.Parse()

	deps, err := scan(*root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "scan:", err)
		os.Exit(2)
	}

	mods := sortedKeys(deps)
	for _, m := range mods {
		fmt.Printf("模块依赖: %s -> %v\n", m, sortedKeys(deps[m]))
	}

	bad := []string{}
	for _, m := range mods {
		for d := range deps[m] {
			isInternal := d == "internal" || strings.Contains(d, "/internal/") || strings.HasSuffix(d, "/internal")
			if isInternal && strings.Split(d, "/")[0] != m {
				bad = append(bad, m+" -> "+d)
			}
		}
	}
	sort.Strings(bad)
	fmt.Printf("跨模块 internal 违规: %d 处 %v\n", len(bad), bad)

	graph := map[string]map[string]bool{}
	fanIn := map[string]int{}
	for _, m := range mods {
		graph[m] = map[string]bool{}
		for d := range deps[m] {
			head := strings.Split(d, "/")[0]
			if head != m {
				graph[m][head] = true
			}
			fanIn[d]++
		}
	}
	cycles := []string{}
	for _, a := range mods {
		for _, b := range sortedKeys(graph[a]) {
			if a < b && graph[b][a] {
				cycles = append(cycles, a+" <-> "+b)
			}
		}
	}
	fmt.Printf("模块级环: %v\n", cycles)

	fan := []string{}
	for k, v := range fanIn {
		fan = append(fan, fmt.Sprintf("%s=%d", k, v))
	}
	sort.Strings(fan)
	fmt.Printf("扇入: %s\n", strings.Join(fan, " "))
}

func scan(root string) (map[string]map[string]bool, error) {
	out := map[string]map[string]bool{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || filepath.Ext(path) != ".go" {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		mod := strings.Split(filepath.ToSlash(rel), "/")[0]
		if out[mod] == nil {
			out[mod] = map[string]bool{}
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			raw, err := strconv.Unquote(imp.Path.Value)
			if err != nil || !strings.HasPrefix(raw, prefix) {
				continue
			}
			out[mod][strings.TrimPrefix(raw, prefix)] = true
		}
		return nil
	})
	return out, err
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
