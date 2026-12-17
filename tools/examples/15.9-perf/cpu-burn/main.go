// 15.9 生产版复现用的 CPU 消耗负载：函数名与 2026-11-22 实测日志里的
// work_math / work_sort / hash_bytes / work_hash / rnd / stage 保持一致，
// 方便读者在本机重跑 perf 链路；重跑后的样本数与占比会漂。
package main

import "time"

//go:noinline
func work_math(x uint64) uint64 {
	for i := 0; i < 3_000_000; i++ {
		x = x*6364136223846793005 + 1442695040888963407
		x ^= x >> 33
	}
	return x
}

//go:noinline
func work_sort(x uint64) uint64 {
	buf := make([]uint64, 64)
	for i := range buf {
		x = x*2862933555777941757 + 3037000493
		buf[i] = x
	}
	for i := 1; i < len(buf); i++ {
		for j := i; j > 0 && buf[j] < buf[j-1]; j-- {
			buf[j], buf[j-1] = buf[j-1], buf[j]
		}
	}
	return buf[0] ^ buf[len(buf)-1]
}

//go:noinline
func hash_bytes(x uint64) uint64 {
	for i := 0; i < 2_000_000; i++ {
		x ^= x << 13
		x ^= x >> 7
		x ^= x << 17
	}
	return x
}

//go:noinline
func work_hash(x uint64) uint64 {
	return hash_bytes(x ^ 0x9e3779b97f4a7c15)
}

//go:noinline
func rnd(x uint64) uint64 {
	x ^= x << 13
	x ^= x >> 7
	return x << 17
}

//go:noinline
func stage(depth int, x uint64) uint64 {
	if depth == 0 {
		return work_math(x) + work_sort(x) + work_hash(x) + rnd(x)
	}
	return stage(depth-1, x+1) + uint64(depth)
}

func main() {
	x := uint64(1)
	for {
		x = stage(4, x)
		_ = time.Now()
	}
}
