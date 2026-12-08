package main

import (
	"strconv"
	"strings"
	"testing"
)

// 5000 行，每行 "sku-N,N\n"——和正文的输入一致。
func rows(n int) []Row {
	out := make([]Row, n)
	for i := range out {
		out[i] = Row{Name: "sku-" + strconv.Itoa(i), N: i}
	}
	return out
}

func BenchmarkConcat(b *testing.B) {
	rs := rows(5000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if len(concat(rs)) == 0 {
			b.Fatal("empty")
		}
	}
}

func BenchmarkBuilder(b *testing.B) {
	rs := rows(5000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if len(builder(rs)) == 0 {
			b.Fatal("empty")
		}
	}
}

// 显式构造"每次 += 都复制前缀"的代价，避免只测到 len() 的开销。
func BenchmarkConcatWrite(b *testing.B) {
	rs := rows(5000)
	b.SetBytes(int64(len(builder(rs))))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = strings.Count(concat(rs), "\n")
	}
}
