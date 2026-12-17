package main

// 原理版：把「基线里没有的问题」挑出来。只依赖标准库，go run gate-min.go 即可跑。
import (
	"fmt"
	"os"
	"strings"
)

// key 只取 文件 + 规则码 + 消息，不含行号：插入几行代码不该让基线失效。
func key(line string) string {
	parts := strings.SplitN(line, ": ", 2)
	if len(parts) != 2 {
		return ""
	}
	tail := strings.SplitN(parts[1], " (", 2)
	if len(tail) != 2 {
		return ""
	}
	return parts[0] + "\t" + strings.TrimSuffix(tail[1], ")") + "\t" + tail[0]
}

func main() {
	base := map[string]bool{}
	if b, err := os.ReadFile("baseline.txt"); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			if k := key(line); k != "" {
				base[k] = true
			}
		}
	}
	report, err := os.ReadFile("report.txt")
	if err != nil {
		fmt.Fprintln(os.Stderr, "读取报告失败:", err)
		os.Exit(2)
	}
	added := 0
	for _, line := range strings.Split(string(report), "\n") {
		k := key(line)
		if k == "" || base[k] {
			continue
		}
		fmt.Println("NEW", line)
		added++
	}
	fmt.Printf("新增 %d 条\n", added)
	if added > 0 {
		os.Exit(1)
	}
}
