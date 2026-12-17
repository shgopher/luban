//go:build timertool

// 计时包装器：跑一条子命令，打印它的真实墙钟耗时（毫秒）。
// 用 Go 而不是 shell date +%s%N，因为 alpine 的 busybox date 不支持 %N。
// 编译：go build -tags=timertool -o timer timer.go
package main

import (
	"fmt"
	"os"
	"os/exec"
	"time"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: timer <label> <cmd> [args...]")
		os.Exit(2)
	}
	label, argv := os.Args[1], os.Args[2:]
	start := time.Now()
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	err := cmd.Run()
	elapsed := time.Since(start).Milliseconds()
	if err != nil {
		fmt.Printf("[%s] 失败，耗时 %dms\n", label, elapsed)
		os.Exit(1)
	}
	fmt.Printf("[%s] 通过，耗时 %dms\n", label, elapsed)
}
