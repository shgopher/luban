// Command principle 用固定输入演示新时代 Go 编程的三道门：版本、并发、测量。
// 只用标准库，不取时间、不用随机数；直接 go run . 即可复跑。
package main

import "fmt"

type api struct {
	name string
	min  int // 这个 API 要求的最低 go 指令版本
}

func gate(decl, need int) string {
	if decl < need {
		return fmt.Sprintf("挡住：声明 go1.%d，API 要 go1.%d（先改合同，再改代码）", decl, need)
	}
	return fmt.Sprintf("放行：声明 go1.%d，API 要 go1.%d", decl, need)
}

func main() {
	fmt.Println("=== 版本门控 ===")
	for _, c := range []struct {
		decl int
		a    api
	}{
		{21, api{"strings.CutLast", 27}},
		{27, api{"errors.AsType", 26}},
		{21, api{"wg.Go", 25}},
	} {
		fmt.Printf("%s → %s\n", c.a.name, gate(c.decl, c.a.min))
	}
	fmt.Println("=== 并发五必查 ===")
	for _, row := range []struct{ item, tool string }{
		{"数据竞争", "go test -race"},
		{"锁顺序", "人工画锁依赖图"},
		{"锁重入", "人工查持锁调用"},
		{"复制 sync 原语", "go vet copylocks"},
		{"goroutine 泄漏", "goroutineleak profile（有盲区）"},
	} {
		fmt.Printf("%s → %s\n", row.item, row.tool)
	}
	fmt.Println("=== 性能决策 ===")
	fmt.Println("没跑 benchmark → 不表态；跑了 -benchmem -count=3 → 才选")
}
