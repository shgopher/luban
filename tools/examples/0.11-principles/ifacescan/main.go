package main

// 扫描 $GOROOT/src，统计接口的方法数分布。
// 只统计能静态数出方法数的接口；含嵌入接口的单独计数、不计入分布。
import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

func main() {
	dist := map[int]int{}
	total, embedded := 0, 0
	err := filepath.WalkDir(filepath.Join(runtime.GOROOT(), "src"), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if n := d.Name(); n == "testdata" || n == "vendor" || strings.HasPrefix(n, ".") {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), p, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil
		}
		ast.Inspect(f, func(n ast.Node) bool {
			ts, ok := n.(*ast.TypeSpec)
			if !ok {
				return true
			}
			it, ok := ts.Type.(*ast.InterfaceType)
			if !ok {
				return true
			}
			total++
			if it.Methods == nil { // interface{}
				dist[0]++
				return true
			}
			k := 0
			for _, m := range it.Methods.List {
				if len(m.Names) == 0 { // 嵌入接口：方法数不可静态判定
					embedded++
					return true
				}
				k++
			}
			dist[k]++
			return true
		})
		return nil
	})
	if err != nil {
		panic(err)
	}

	keys, sum := []int{}, 0
	for k, v := range dist {
		keys = append(keys, k)
		sum += v
	}
	sort.Ints(keys)
	over3, cum, median := 0, 0, 0
	for _, k := range keys {
		if k > 3 {
			over3 += dist[k]
		}
		if cum += dist[k]; cum*2 >= sum && median == 0 {
			median = k
		}
	}
	fmt.Printf("接口声明 %d 个，可静态计数 %d 个，含嵌入接口 %d 个\n", total, sum, embedded)
	for _, k := range keys {
		if k <= 3 {
			fmt.Printf("  %d 个方法：%3d 个（%5.1f%%）\n", k, dist[k], 100*float64(dist[k])/float64(sum))
		}
	}
	fmt.Printf("  >3 个方法：%3d 个（%5.1f%%）\n", over3, 100*float64(over3)/float64(sum))
	fmt.Printf("单方法接口占比 %.1f%%，中位数 %d 个方法\n", 100*float64(dist[1])/float64(sum), median)
}
