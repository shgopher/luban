package main

import "testing"

// 1e6 元素，比较「不预分配」与「一次分够」的时间与分配。
func BenchmarkAppendNoPrealloc(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		var s []int
		for j := 0; j < 1_000_000; j++ {
			s = append(s, j)
		}
		sinkSlice = s
	}
}

func BenchmarkAppendPrealloc(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s := make([]int, 0, 1_000_000)
		for j := 0; j < 1_000_000; j++ {
			s = append(s, j)
		}
		sinkSlice = s
	}
}

func BenchmarkMapNoPrealloc(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		m := map[int]int{}
		for j := 0; j < 1_000_000; j++ {
			m[j] = j
		}
		sinkMap = m
	}
}

func BenchmarkMapPrealloc(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		m := make(map[int]int, 1_000_000)
		for j := 0; j < 1_000_000; j++ {
			m[j] = j
		}
		sinkMap = m
	}
}

// sink 是包级变量，防止编译器把整个循环优化掉。
var (
	sinkSlice []int
	sinkMap   map[int]int
)
