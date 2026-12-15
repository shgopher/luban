package main

import "fmt"

// path 是一次请求的数据路径账。
// moves：数据从一处内存搬到另一处的次数，DMA 搬运和 CPU 拷贝都算一次。
// cpu：其中由 CPU 执行的拷贝次数，也就是"零拷贝"要消掉的部分。
// calls：每次请求发起的系统调用次数。
type path struct {
	name  string
	moves int
	cpu   int
	calls int
}

func main() {
	const fileMiB = 12
	const reqs = 3

	paths := []path{
		{"read+write", 4, 2, 2},
		{"mmap+write", 3, 1, 2},
		{"sendfile", 3, 1, 1},
		{"sendfile+SG", 2, 0, 1},
	}

	fmt.Printf("file=%dMiB requests=%d\n", fileMiB, reqs)
	for _, p := range paths {
		fmt.Printf("%-13s moves=%2d cpu_copy=%d syscalls=%d cpu_bytes=%dMiB\n",
			p.name, p.moves*reqs, p.cpu*reqs, p.calls*reqs, p.cpu*fileMiB*reqs)
	}
}
