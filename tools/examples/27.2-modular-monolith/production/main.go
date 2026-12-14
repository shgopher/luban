// 生产版：把模块边界写成 CI 门禁。
// 真实扫描 Go 源码的 import，按规则判定，违规退出码 2，干净退出码 0。
// -dry-run 只报告不失败，用于给存量工程逐步上规则。
package main

import (
	"flag"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const modulePrefix = "example.com/app/modules/"

type problem struct {
	kind string // internal / cycle
	msg  string
}

// 从文件路径推出它属于哪个模块：.../modules/order/domain/x.go -> order
func ownerOf(root, file string) string {
	rel, _ := filepath.Rel(root, file)
	parts := strings.Split(filepath.ToSlash(rel), "/")
	for i, p := range parts {
		if p == "modules" && i+1 < len(parts) {
			return parts[i+1]
		}
	}
	return ""
}

func scan(root string) ([]problem, map[string]int) {
	var probs []problem
	fan := map[string]int{}
	graph := map[string]map[string]bool{}
	fset := token.NewFileSet()
	_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		f, e := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if e != nil {
			return nil
		}
		owner := ownerOf(root, path)
		if owner == "" {
			return nil
		}
		if graph[owner] == nil {
			graph[owner] = map[string]bool{}
		}
		for _, im := range f.Imports {
			p := strings.Trim(im.Path.Value, `"`)
			if !strings.HasPrefix(p, modulePrefix) {
				continue
			}
			rest := strings.TrimPrefix(p, modulePrefix)
			target := strings.Split(rest, "/")[0]
			if strings.Contains(rest, "/internal/") && target != owner {
				probs = append(probs, problem{"internal", fmt.Sprintf("%s imports %s", ownerOf(root, path), p)})
			}
			graph[owner][target] = true
			fan[p]++
		}
		return nil
	})
	mods := make([]string, 0, len(graph))
	for m := range graph {
		mods = append(mods, m)
	}
	sort.Strings(mods)
	for _, a := range mods {
		for _, b := range mods {
			if a < b && graph[a][b] && graph[b][a] {
				probs = append(probs, problem{"cycle", a + " <-> " + b})
			}
		}
	}
	return probs, fan
}

func main() {
	root := flag.String("root", "fixture-bad", "Go 源码根目录，其下要有 modules/")
	dry := flag.Bool("dry-run", false, "只报告不失败（退出码 0）")
	flag.Parse()

	if st, err := os.Stat(filepath.Join(*root, "modules")); err != nil || !st.IsDir() {
		fmt.Fprintf(os.Stderr, "CONFIG ERROR: %s/modules 不存在（缺什么条件：可扫描的 Go 源码树）\n", *root)
		os.Exit(1)
	}

	probs, _ := scan(*root)
	fmt.Printf("scan root=%s dry-run=%t\n", *root, *dry)
	if len(probs) == 0 {
		fmt.Println("OK: 0 处违规，边界规则通过")
		return
	}
	for _, p := range probs {
		fmt.Printf("VIOLATION [%s] %s\n", p.kind, p.msg)
	}
	fmt.Printf("FAIL: %d 处违规\n", len(probs))
	if !*dry {
		os.Exit(2)
	}
	fmt.Println("DRY-RUN: 仅报告，不阻断合并（退出码 0）")
}
