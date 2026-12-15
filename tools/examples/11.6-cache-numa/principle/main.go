package main

import "fmt"

// 原理版：用整数把「一次访问要碰几条缓存行」「一次写要让几个核重新拿所有权」算清楚。
// 这不是性能实测；生产版在下一层用真实 perf / numactl 验证可测到的部分。
const (
	lineBytes = 64 // x86 常见缓存行大小，生产版用 getconf 核对
	writes    = 1000000
)

func main() {
	const elems = 64
	const elemBytes = 8
	totalBytes := elems * elemBytes

	// 顺序访问：一条 64B 行装 8 个 uint64，64 个元素跨 8 行。
	sequentialLines := (totalBytes + lineBytes - 1) / lineBytes
	// 每 8 个元素跨一行；步长正好 64B 时，每次都落到新行。
	strideLines := elems
	// 链表节点若各自分配，地址不连续；按最坏情况一节点一行算。
	pointerLines := elems

	// 两个核交替写同一行：第 1 次写建立所有权，之后每次都让另一个核失效重取。
	sameLineTransfers := 2*writes - 1
	// 分片到两行后，两边各写自己的行，不需要互相转移所有权。
	paddedTransfers := 0

	fmt.Printf("assumed_line_bytes=%d elements=%d element_bytes=%d total_bytes=%d\n",
		lineBytes, elems, elemBytes, totalBytes)
	fmt.Printf("sequential lines=%d\n", sequentialLines)
	fmt.Printf("stride64B  lines=%d\n", strideLines)
	fmt.Printf("pointer    lines=%d\n", pointerLines)
	fmt.Printf("false_share writes_per_core=%d same_line_transfers=%d padded_transfers=%d\n",
		writes, sameLineTransfers, paddedTransfers)
	fmt.Printf("numa nodes=1 local_access_model=1000 remote_access=unverified\n")
}
