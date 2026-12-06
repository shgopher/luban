package main

import (
	"testing"
)

var sinkInt int

func BenchmarkHandBinary1e7(b *testing.B) {
	ensureData()
	b.ReportAllocs()
	s := 0
	for i := 0; i < b.N; i++ {
		x := keys[i%len(keys)]
		lo, hi := 0, n
		for lo < hi {
			mid := int(uint(lo+hi) >> 1)
			if sortedArr[mid] < x {
				lo = mid + 1
			} else {
				hi = mid
			}
		}
		s += lo
	}
	sinkInt = s
}

func BenchmarkSortSearch1e7(b *testing.B) {
	ensureData()
	b.ReportAllocs()
	s := 0
	for i := 0; i < b.N; i++ {
		s += sortSearchInt64(sortedArr, keys[i%len(keys)])
	}
	sinkInt = s
}

func BenchmarkMapLookup1e7(b *testing.B) {
	ensureData()
	if idxMap == nil {
		buildMap()
	}
	b.ReportAllocs()
	s := 0
	for i := 0; i < b.N; i++ {
		s += int(idxMap[keys[i%len(keys)]])
	}
	sinkInt = s
}

// BenchmarkLinearScan1e7：每个 key 都从 0 扫到它出现的位置，键均匀分布，
// 所以平均扫 500 万条。用 -benchtime 300x 跑，默认 1s 跑不完一轮。
func BenchmarkLinearScan1e7(b *testing.B) {
	ensureData()
	b.ReportAllocs()
	s := 0
	for i := 0; i < b.N; i++ {
		x := keys[i%len(keys)]
		for j := 0; j < n; j++ {
			if sortedArr[j] == x {
				s += j
				break
			}
		}
	}
	sinkInt = s
}

// BenchmarkShiftMiddle1e7：在中间插入一个元素，要挪后半段 500 万个 int64（40 MB）。
// 这里只测 memmove 本身，不含扩容分配。
func BenchmarkShiftMiddle1e7(b *testing.B) {
	ensureData()
	buf := make([]int64, n+1)
	copy(buf, sortedArr)
	b.ReportAllocs()
	b.SetBytes(int64(n / 2 * 8))
	for i := 0; i < b.N; i++ {
		copy(buf[n/2+1:], buf[n/2:])
		buf[n/2] = -1
	}
	sinkInt += int(buf[n/2])
}
