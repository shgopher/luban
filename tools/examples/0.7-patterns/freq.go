package main

import (
	"fmt"
	"sync"
	"sync/atomic"
)

// ---------- 适配器 ----------
// 目标接口：业务只想要一个 Log(msg)。
type Logger interface{ Log(msg string) }

// 现成的东西：第三方 SDK 只会 WriteLine。
type legacySDK struct{ prefix string }

func (s legacySDK) WriteLine(text string) { fmt.Println(s.prefix, text) }

// 适配器：把 WriteLine 翻译成 Log；业务侧拿到的仍然只是一个 Logger。
type logAdapter struct{ sdk legacySDK }

func (a logAdapter) Log(msg string) { a.sdk.WriteLine("[app] " + msg) }

// ---------- 代理 ----------
// 代理和真对象实现同一个接口，在中间加「权限 + 懒加载」。
type Querier interface{ Query(sql string) string }

type realDB struct{ connected bool }

func (d *realDB) Query(sql string) string {
	d.connected = true
	return "rows(" + sql + ")"
}

type dbProxy struct {
	inner *realDB
	token string
}

func (p *dbProxy) Query(sql string) string {
	if p.token != "admin" {
		return "permission denied"
	}
	return p.inner.Query(sql) // 第一次真的要用时才连
}

// ---------- 门面 ----------
// 三个子系统各有各的调用顺序，门面把它们收成一个方法。
type inventory struct{}

func (inventory) Lock(sku string) bool { return sku != "sold-out" }

type payment struct{}

func (payment) Charge(cents int) bool { return cents > 0 }

type shipping struct{}

func (shipping) Create(orderID string) {}

type Checkout struct {
	inv  inventory
	pay  payment
	ship shipping
}

func (c Checkout) PlaceOrder(sku string, cents int) string {
	if !c.inv.Lock(sku) {
		return "库存不足"
	}
	if !c.pay.Charge(cents) {
		return "扣款失败"
	}
	c.ship.Create("ord-1")
	return "下单成功"
}

// ---------- 组合 ----------
// 叶子（文件）和容器（目录）实现同一个接口，一段递归走完整棵树。
type node interface{ Size() int }

type file struct{ n int }

func (f file) Size() int { return f.n }

type dir struct{ children []node }

func (d dir) Size() int {
	s := 0
	for _, c := range d.children {
		s += c.Size()
	}
	return s
}

// ---------- 单例 ----------
var (
	once     sync.Once
	shared   *config
	initRuns int32
)

type config struct{ env string }

func Config() *config {
	once.Do(func() {
		atomic.AddInt32(&initRuns, 1)
		shared = &config{env: "prod"}
	})
	return shared
}
