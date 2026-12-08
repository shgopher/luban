package main

import "testing"

var (
	kind   = "vip"
	amount = 300
	sink   int

	funcRules  = buildFuncRules(cfg)
	ifaceRules = buildIfaceRules(cfg)
	lastRule   Rule // 让接口值逃逸到堆上，模拟「挂到订单对象上」
)

// A：switch，编译期把分支排好，没有间接。
func BenchmarkSwitch(b *testing.B) {
	for i := 0; i < b.N; i++ {
		sink = priceIfElse(kind, amount)
	}
}

// B1：函数值已经解析好，只测「一次函数值调用」。
func BenchmarkFuncResolved(b *testing.B) {
	f := funcRules[kind]
	for i := 0; i < b.N; i++ {
		sink = f(amount)
	}
}

// C1：接口已经解析好，只测「一次动态派发」。
func BenchmarkIfaceResolved(b *testing.B) {
	r := ifaceRules[kind]
	for i := 0; i < b.N; i++ {
		sink = r.Apply(amount)
	}
}

// B2：每请求查一次 map，再调函数值。
func BenchmarkFuncLookup(b *testing.B) {
	for i := 0; i < b.N; i++ {
		sink = funcRules[kind](amount)
	}
}

// C2：每请求查一次 map，再动态派发。
func BenchmarkIfaceLookup(b *testing.B) {
	for i := 0; i < b.N; i++ {
		sink = ifaceRules[kind].Apply(amount)
	}
}

// C3：每请求现造接口值并挂到包级变量上（逃逸）。
func BenchmarkIfaceEscape(b *testing.B) {
	for i := 0; i < b.N; i++ {
		lastRule = NewRule(90)
		sink = lastRule.Apply(amount)
	}
}
