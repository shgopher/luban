package main

import (
	"fmt"
	"os"
)

// 生产版失败路径：在 64 MiB 内存限额里写满 200 MiB，触发容器 OOM。
func main() {
	b := make([]byte, 200<<20)
	for i := range b {
		b[i] = byte(i)
	}
	fmt.Fprintln(os.Stdout, len(b))
}
