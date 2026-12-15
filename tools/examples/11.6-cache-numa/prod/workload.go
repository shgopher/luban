package main

import (
	"flag"
	"fmt"
	"os"
	"time"
)

// 生产版载荷：同一块 []uint64，顺序走一遍和按奇数步长跳一遍，工作量都是 n 次加法。
// n 取 2 的幂，步长取奇数，保证 shuffle 模式把每个元素恰好访问一次。
func main() {
	mode := flag.String("mode", "seq", "seq or shuffle")
	n := flag.Int("n", 1<<23, "element count, power of two")
	loops := flag.Int("loops", 1, "passes over the array")
	flag.Parse()

	if *mode != "seq" && *mode != "shuffle" {
		fmt.Fprintf(os.Stderr, "bad mode=%q (want seq or shuffle)\n", *mode)
		os.Exit(2)
	}
	if *n <= 0 || *n&(*n-1) != 0 {
		fmt.Fprintf(os.Stderr, "bad n=%d (want power of two)\n", *n)
		os.Exit(2)
	}
	if *loops <= 0 {
		fmt.Fprintf(os.Stderr, "bad loops=%d (want > 0)\n", *loops)
		os.Exit(2)
	}

	data := make([]uint64, *n)
	for i := range data {
		data[i] = uint64(i&0x3f) + 1
	}

	const prime uint64 = 0x9E3779B1
	var sum uint64
	start := time.Now()
	for loop := 0; loop < *loops; loop++ {
		if *mode == "seq" {
			for i := 0; i < *n; i++ {
				sum += data[i]
			}
			continue
		}
		idx := uint64(0)
		for i := 0; i < *n; i++ {
			idx = (idx + prime) & uint64(*n-1)
			sum += data[idx]
		}
	}
	elapsed := time.Since(start)

	fmt.Printf("mode=%s elements=%d bytes=%d loops=%d sum=%d ns=%d\n",
		*mode, *n, *n*8, *loops, sum, elapsed.Nanoseconds())
}
