package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"sort"
	"strings"
)

// 被检查的样本：故意写了四种不一致——同一概念三种命名、一个长函数、深嵌套、多参数。
const sample = `package order

import "errors"

type Item struct {
	Price int64
	Qty   int
}

type Order struct {
	UserID string
	Amount int64
}

func ValidateAndPrice(userId string, items []Item, coupon string, vip bool, region string) (int64, error) {
	total := int64(0)
	for _, it := range items {
		if it.Price > 0 {
			if it.Qty > 0 {
				if coupon != "" {
					if vip {
						total += it.Price * int64(it.Qty) * 9 / 10
					} else {
						total += it.Price * int64(it.Qty)
					}
				} else {
					total += it.Price * int64(it.Qty)
				}
			}
		}
	}
	if region == "" || userId == "" {
		return 0, errors.New("bad params")
	}
	return total, nil
}

func uid(o Order) string {
	return o.UserID
}

func Price(items []Item) int64 {
	var sum int64
	for _, it := range items {
		sum += it.Price * int64(it.Qty)
	}
	return sum
}
`

type fn struct {
	name   string
	lines  int
	params int
	cc     int
	depth  int
}

func main() {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "sample.go", sample, 0)
	if err != nil {
		panic(err)
	}

	var fns []fn
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			continue
		}
		start := fset.Position(fd.Pos()).Line
		end := fset.Position(fd.End()).Line
		fns = append(fns, fn{
			name:   fd.Name.Name,
			lines:  end - start + 1,
			params: fd.Type.Params.NumFields(),
			cc:     complexity(fd.Body),
			depth:  maxDepth(fd.Body.List, 0),
		})
	}

	fmt.Println("【一】函数级度量（阈值：行数 ≤40、参数 ≤4、圈复杂度 ≤10、嵌套 ≤3）")
	fmt.Printf("%-18s %6s %6s %6s %6s  %s\n", "函数", "行数", "参数", "复杂度", "嵌套", "判定")
	for _, x := range fns {
		var bad []string
		if x.lines > 40 {
			bad = append(bad, "过长")
		}
		if x.params > 4 {
			bad = append(bad, "参数多")
		}
		if x.cc > 10 {
			bad = append(bad, "复杂")
		}
		if x.depth > 3 {
			bad = append(bad, "嵌套深")
		}
		verdict := "OK"
		if len(bad) > 0 {
			verdict = strings.Join(bad, "/")
		}
		fmt.Printf("%-18s %6d %6d %6d %6d  %s\n", x.name, x.lines, x.params, x.cc, x.depth, verdict)
	}

	// 二、命名一致性：把同一概念的写法变体列成词表，统计出现次数
	groups := map[string][]string{
		"用户 ID": {"userid", "uid", "userno", "user_uuid"},
	}
	counts := map[string]int{}
	ids := map[string]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			norm := strings.ToLower(strings.ReplaceAll(id.Name, "_", ""))
			ids[id.Name] = true
			for _, variants := range groups {
				for _, v := range variants {
					if norm == v {
						counts[id.Name]++
					}
				}
			}
		}
		return true
	})

	fmt.Println("\n【二】命名一致性：同一概念（用户 ID）的写法")
	var names []string
	for k := range counts {
		names = append(names, k)
	}
	sort.Strings(names)
	total := 0
	for _, n := range names {
		total += counts[n]
		fmt.Printf("%-10s 出现 %d 次\n", n, counts[n])
	}
	fmt.Printf("共 %d 种写法 / %d 次出现 → 一致性得分 %.0f/100（单一写法 = 100）\n",
		len(names), total, 100.0/float64(len(names)))

	// 三、标识符风格：短名占比
	short := 0
	var lengths []int
	for id := range ids {
		lengths = append(lengths, len(id))
		if len(id) <= 2 {
			short++
		}
	}
	sort.Ints(lengths)
	mean := 0.0
	for _, l := range lengths {
		mean += float64(l)
	}
	mean /= float64(len(lengths))
	fmt.Println("\n【三】标识符风格（会影响扫描速度，不影响正确性）")
	fmt.Printf("不同标识符 %d 个，平均长度 %.1f 字符，≤2 字符占 %.1f%%（%d 个）\n",
		len(lengths), mean, float64(short)/float64(len(lengths))*100, short)
	fmt.Printf("中位数 %d 字符，最长 %d 字符\n", lengths[len(lengths)/2], lengths[len(lengths)-1])
}

func complexity(n ast.Node) int {
	cc := 1
	ast.Inspect(n, func(x ast.Node) bool {
		switch s := x.(type) {
		case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.CaseClause, *ast.CommClause:
			cc++
		case *ast.BinaryExpr:
			if s.Op == token.LAND || s.Op == token.LOR {
				cc++
			}
		}
		return true
	})
	return cc
}

func maxDepth(stmts []ast.Stmt, cur int) int {
	best := cur
	for _, s := range stmts {
		switch v := s.(type) {
		case *ast.IfStmt:
			best = max(best, maxDepth(v.Body.List, cur+1))
			if v.Else != nil {
				if e, ok := v.Else.(*ast.BlockStmt); ok {
					best = max(best, maxDepth(e.List, cur+1))
				} else if e2, ok := v.Else.(*ast.IfStmt); ok {
					best = max(best, maxDepth([]ast.Stmt{e2}, cur+1))
				}
			}
		case *ast.ForStmt:
			best = max(best, maxDepth(v.Body.List, cur+1))
		case *ast.RangeStmt:
			best = max(best, maxDepth(v.Body.List, cur+1))
		case *ast.SwitchStmt:
			best = max(best, maxDepth(v.Body.List, cur+1))
		case *ast.BlockStmt:
			best = max(best, maxDepth(v.List, cur+1))
		}
	}
	return best
}
