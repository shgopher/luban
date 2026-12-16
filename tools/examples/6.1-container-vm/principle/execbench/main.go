// 容器启动最核心的一步：fork + exec 一个新进程，没有 guest 内核要引导。
// 固定 200 次 /bin/true，打印平均耗时；具体数字随机器负载浮动。
// 跑法：go run main.go（Linux / macOS 均可，从 PATH 找 true）
package main

import (
	"fmt"
	"os/exec"
	"time"
)

func main() {
	bin, err := exec.LookPath("true")
	if err != nil {
		panic(err)
	}
	const n = 200
	start := time.Now()
	for i := 0; i < n; i++ {
		if err := exec.Command(bin).Run(); err != nil {
			panic(err)
		}
	}
	fmt.Printf("fork+exec %s %d 次，平均 %v/次\n", bin, n, time.Since(start)/n)
}
