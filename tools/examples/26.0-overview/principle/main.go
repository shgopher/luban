// 两笔账的教学模型：输入写在下面，输出与正文手算逐字对齐。
// 它只算「换实现要改几个文件」「加一条规则动几个位置」，不测性能。
package main

import (
	"crypto/sha256"
	"fmt"
	"os"
)

func main() {
	direct := []string{"direct/service/service.go", "direct/cmd/main.go"}
	inverted := []string{"cmd/db2/main.go"}
	roleSplit := []string{"controller/order.go", "service/order.go", "dao/order.go", "view/order.go"}
	reasonSplit := []string{"domain/order.go"}

	fmt.Println("第 26 章概论：两笔账（输入见 README）")
	fmt.Printf("账一 换实现：直连改 %d 个文件 %v\n", len(direct), direct)
	fmt.Printf("账一 换实现：倒置改 %d 个文件 %v，业务文件 0 个\n", len(inverted), inverted)
	fmt.Printf("账二 加折扣规则：按技术角色动 %d 处 %v\n", len(roleSplit), roleSplit)
	fmt.Printf("账二 加折扣规则：按变化原因动 %d 处 %v\n", len(reasonSplit), reasonSplit)

	for _, p := range []string{"domain/order.go", "usecase/service.go"} {
		b, err := os.ReadFile(p)
		if err != nil {
			panic(err)
		}
		fmt.Printf("业务文件 sha256 %s=%x\n", p, sha256.Sum256(b))
	}
}
