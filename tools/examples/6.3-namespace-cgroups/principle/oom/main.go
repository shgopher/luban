// 生产版失败路径用：不断分配并逐页写入内存，触发 cgroup 内存上限。
// 编成静态二进制挂进容器；容器限 32MiB 时应在 30 MiB 附近被 OOM Kill。
package main

import "fmt"

func main() {
	fmt.Println("start allocating")
	var keep [][]byte
	for i := 1; i <= 200; i++ {
		b := make([]byte, 1<<20) // 1 MiB
		for j := range b {
			b[j] = byte(i) // 真正落页，避免只分配虚拟地址
		}
		keep = append(keep, b)
		fmt.Printf("allocated_MiB=%d\n", i)
	}
	fmt.Println("unexpected success", len(keep))
}
