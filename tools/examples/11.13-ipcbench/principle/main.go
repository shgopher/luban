package main

// 固定输入 1 / 4096 / 8192 字节；只数通道动作，不测墙上时间。
// write 经「用户→内核」一次拷贝，read 经「内核→用户」一次拷贝；共享内存用一个字节切片代表同页。
// 为把账本露出来，示例省略错误处理；真实两进程 mmap 与完整生产代码在 prod/ 下。

import (
	"fmt"
	"io"
	"os"
	"sync/atomic"
)

func main() {
	sizes := []int{1, 4096, 8192}
	pr, pw, _ := os.Pipe()
	total, copies := 0, 0
	for _, n := range sizes {
		total += n
		_, _ = pw.Write(make([]byte, n))
		copies += n // 用户 → 内核
		got := make([]byte, n)
		_, _ = io.ReadFull(pr, got)
		copies += n // 内核 → 用户
	}
	pr.Close()
	pw.Close()
	fmt.Printf("pipe bytes=%d copies=%d roundtrips=%d\n", total, copies, len(sizes))

	page := make([]byte, 8192) // 共享页
	seq := new(uint32)
	for i, n := range sizes {
		page[n-1] = byte(i + 1)
		atomic.StoreUint32(seq, uint32(i+1)) // 先写数据，再发布序号
		if atomic.LoadUint32(seq) != uint32(i+1) {
			panic("lost")
		}
	}
	fmt.Printf("shm  bytes=%d copies=0 roundtrips=%d\n", total, len(sizes))
}
