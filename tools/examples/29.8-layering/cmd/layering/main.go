package main

import (
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

var allow = map[string]map[string]bool{
	"interfaces":     {"interfaces": true, "application": true},
	"application":    {"application": true, "domain": true},
	"domain":         {"domain": true},
	"infrastructure": {"infrastructure": true, "domain": true},
}

func main() {
	root, prefix := "fixtures/clean", "shop/order/"
	if len(os.Args) > 1 {
		root = os.Args[1]
	}
	if len(os.Args) > 2 {
		prefix = os.Args[2]
	}
	bad := 0
	filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		rel := filepath.ToSlash(path[len(root):])
		parts := strings.Split(strings.TrimPrefix(rel, "/"), "/")
		src := parts[0]
		if allow[src] == nil {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, im := range f.Imports {
			p := strings.Trim(im.Path.Value, `"`)
			if !strings.HasPrefix(p, prefix) {
				continue
			}
			tail := strings.Split(strings.TrimPrefix(p, prefix), "/")
			where := fmt.Sprintf("%s → %s", rel, p)
			if !allow[src][tail[0]] {
				fmt.Printf("ILLEGAL %s\n         %s 不能依赖 %s（严格分层）\n", where, src, tail[0])
				bad++
				continue
			}
			if src == "domain" && tail[0] == "domain" && len(parts) > 1 && len(tail) > 1 && parts[1] != tail[1] {
				fmt.Printf("CROSS-AGG %s\n          聚合 %s 直接依赖聚合 %s：跨聚合必须走应用层\n", where, parts[1], tail[1])
				bad++
			}
		}
		return nil
	})
	if bad > 0 {
		fmt.Printf("\n结论：发现 %d 处违规\n", bad)
		os.Exit(1)
	}
	fmt.Println("\n结论：分层依赖全部合规")
}
