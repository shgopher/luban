// 打印自己的 PID 并保持运行，供宿主机从 /proc/<pid>/environ 与 /proc/<pid>/cmdline 观察。
package main

import (
	"fmt"
	"os"
	"time"
)

func main() {
	fmt.Printf("pid=%d\n", os.Getpid())
	time.Sleep(90 * time.Second)
}
