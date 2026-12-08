package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"sync"
)

func main() {
	fmt.Printf("env: %s %s/%s GOMAXPROCS=%d\n\n", runtime.Version(), runtime.GOOS, runtime.GOARCH, runtime.GOMAXPROCS(0))

	fr := buildFuncRules(cfg)
	ir := buildIfaceRules(cfg)

	const amount = 300
	fmt.Println("① 同样算 300 元，三种写法必须给出同一个数")
	for _, k := range []string{"normal", "vip", "svip", "promo"} {
		fmt.Printf("  %-6s if-else=%3d funcval=%3d iface=%3d\n", k, priceIfElse(k, amount), fr[k](amount), ir[k].Apply(amount))
	}

	fmt.Println("\n② 加一档「新人首单 95 折」，只动配置，三种写法各是什么反应")
	cfg["newbie"] = discount{rate: 95}
	fr = buildFuncRules(cfg)
	ir = buildIfaceRules(cfg)
	fmt.Printf("  %-6s if-else=%3d funcval=%3d iface=%3d\n", "newbie", priceIfElse("newbie", amount), fr["newbie"](amount), ir["newbie"].Apply(amount))
	fmt.Println("  if-else 那列仍是 300：switch 里没有 newbie 分支，配置加了不生效")

	fmt.Println("\n③ functional options：不传就走默认值，传了就覆盖")
	s := NewServer(WithAddr(":9090"), WithTLS())
	fmt.Printf("  addr=%s timeout=%ds maxconns=%d tls=%v\n", s.Addr, s.ReadTimeout, s.MaxConns, s.EnableTLS)
	d := NewServer()
	fmt.Printf("  addr=%s timeout=%ds maxconns=%d tls=%v\n", d.Addr, d.ReadTimeout, d.MaxConns, d.EnableTLS)

	fmt.Println("\n④ 中间件链：注册顺序 = 执行顺序，进出是反的（洋葱）")
	final := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Println("  命中最终 handler")
		w.WriteHeader(http.StatusOK)
	})
	h := Chain(final, WithTrace("鉴权"), WithTrace("限流"), WithTrace("日志"))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/pay", nil))

	fmt.Println("\n⑤ 适配器：方法名从 WriteLine 翻译成 Log，调用方只认识 Logger")
	var lg Logger = logAdapter{sdk: legacySDK{prefix: "[sdk]"}}
	lg.Log("下单成功")

	fmt.Println("\n⑥ 代理：同一个 Query 接口，权限与懒加载都在代理里")
	px := &dbProxy{inner: &realDB{}}
	fmt.Println("  无 token:", px.Query("select 1"))
	px.token = "admin"
	fmt.Println("  有 token:", px.Query("select 1"))

	fmt.Println("\n⑦ 门面：调用方只认识 Checkout.PlaceOrder")
	c := Checkout{}
	fmt.Println("  正常下单:", c.PlaceOrder("sku-1", 9900))
	fmt.Println("  卖完了: ", c.PlaceOrder("sold-out", 9900))

	fmt.Println("\n⑧ 组合：文件与目录实现同一个 Size，一段递归求和")
	tree := dir{children: []node{file{3}, dir{children: []node{file{5}, file{7}}}}}
	fmt.Println("  总大小:", tree.Size())

	fmt.Println("\n⑨ 单例：8 个 goroutine 抢初始化，只跑一次")
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _ = Config() }()
	}
	wg.Wait()
	fmt.Println("  初始化执行次数:", initRuns, "· 拿到同一个对象:", Config() == shared)
}
