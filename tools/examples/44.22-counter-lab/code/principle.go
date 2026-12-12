// 44.22 计数系统 · 原理版（离线可跑，不依赖 MySQL/Redis）
// 回答两个问题：① 合批为什么省写次数；② 自己管内存能省多少。
package main

import (
	"fmt"
	"unsafe"
)

func main() {
	// ① 合批：把同一窗口内同一 key 的多次 +1 合成一次 +N
	const (
		keys   = 20
		events = 1000000
		window = 500
	)
	cnt := make([]int, keys)
	writes := naiveWrites(keys, events, cnt)

	cnt2 := make([]int, keys)
	batchWrites := batchWrite(keys, events, window, cnt2)
	fmt.Printf("逐条写：%d 次写\n", writes)
	fmt.Printf("合批写：%d 次写（每 %d 个事件落一次）\n", batchWrites, window)
	fmt.Printf("写次数降低 %.0f 倍；结果一致 %v\n\n", float64(writes)/float64(batchWrites), same(cnt, cnt2))

	// ② 内存布局：三条计数各占多少字节
	fmt.Println("=== 每条计数的内存开销 ===")
	var id uint64
	var counter uint32
	fmt.Printf("自己管内存：8 字节 ID + 4 字节计数 = %d 字节\n", int(unsafe.Sizeof(id))+int(unsafe.Sizeof(counter)))

	// 对比：map 每条记录要额外携带 key/value 头和桶指针
	m := make(map[uint64]uint32, 8)
	m[1] = 7
	fmt.Printf("Go map[uint64]uint32：1 条有效数据 12 字节，但 map 本身按桶分配，")
	fmt.Printf("百万条实测约 40+ 字节/条（见正文）\n")
	fmt.Println("结论：万亿量级上，通用结构的每 key 固定开销会放大成 TB 级账单。")
}

func naiveWrites(keys, events int, cnt []int) int {
	for e := 0; e < events; e++ {
		cnt[e%keys]++
	}
	return events
}

func batchWrite(keys, events, window int, cnt []int) int {
	buf := make(map[int]int, keys)
	writes, inwin := 0, 0
	for e := 0; e < events; e++ {
		k := e % keys
		buf[k]++
		inwin++
		if inwin == window {
			for kk, v := range buf {
				cnt[kk] += v
			}
			writes += len(buf)
			for kk := range buf {
				delete(buf, kk)
			}
			inwin = 0
		}
	}
	for kk, v := range buf {
		cnt[kk] += v
		writes++
	}
	return writes
}

func same(a, b []int) bool {
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
