package main

import "testing"

// ---------- 策略：接口 / 函数值，复用 / 每次重建 ----------

type Pricer interface{ Price(cents int) int }

type ratePricer struct{ rate int }

func (p ratePricer) Price(c int) int { return c * p.rate / 100 }

type priceFn func(int) int

func makeFn(rate int) priceFn { return func(c int) int { return c * rate / 100 } }

type box struct{ P Pricer }

var globalBox box
var globalFn priceFn
var sink int

//go:noinline
func useIface(p Pricer, c int) int { return p.Price(c) }

//go:noinline
func useFn(f priceFn, c int) int { return f(c) }

//go:noinline
func ifacePerCall(c int) int {
	globalBox = box{P: ratePricer{rate: 80}} // 每次重建
	return globalBox.P.Price(c)
}

//go:noinline
func fnPerCall(c int) int {
	globalFn = makeFn(80) // 每次重建，闭包捕获 rate
	return globalFn(c)
}

func BenchmarkIfaceReuse(b *testing.B) {
	var p Pricer = ratePricer{rate: 80}
	for i := 0; i < b.N; i++ {
		sink = useIface(p, 20000)
	}
}

func BenchmarkFnReuse(b *testing.B) {
	f := makeFn(80)
	for i := 0; i < b.N; i++ {
		sink = useFn(f, 20000)
	}
}

func BenchmarkIfacePerCall(b *testing.B) {
	for i := 0; i < b.N; i++ {
		sink = ifacePerCall(20000)
	}
}

func BenchmarkFnPerCall(b *testing.B) {
	for i := 0; i < b.N; i++ {
		sink = fnPerCall(20000)
	}
}

// ---------- 迭代器：iter.Seq vs 手写循环 ----------

func BenchmarkSumSeq(b *testing.B) {
	for i := 0; i < b.N; i++ {
		sink = sumSeq(1000)
	}
}

func BenchmarkSumLoop(b *testing.B) {
	for i := 0; i < b.N; i++ {
		sink = sumLoop(1000)
	}
}
