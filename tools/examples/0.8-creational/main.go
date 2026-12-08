package main

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
)

var errEmptyAddr = errors.New("addr 不能为空")

func main() {
	fmt.Printf("env: %s %s/%s GOMAXPROCS=%d\n\n", runtime.Version(), runtime.GOOS, runtime.GOARCH, runtime.GOMAXPROCS(0))

	demoSingleton()
	demoFactory()
	demoOptions()
	demoClone()
	demoDI()
}

func demoSingleton() {
	fmt.Println("① 单例：1000 个 goroutine 同时起跑，各初始化了几次")
	const n = 1000
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if DB() == nil {
				panic("拿到 nil 实例")
			}
		}()
	}
	close(start)
	wg.Wait()

	var wg2 sync.WaitGroup
	start2 := make(chan struct{})
	for i := 0; i < n; i++ {
		wg2.Add(1)
		go func() {
			defer wg2.Done()
			<-start2
			DBUnsafe()
		}()
	}
	close(start2)
	wg2.Wait()

	fmt.Printf("  sync.Once：%d 个 goroutine，初始化执行 %d 次\n", n, atomic.LoadInt32(&onceOpens))
	fmt.Printf("  if x == nil：%d 个 goroutine，初始化执行 %d 次\n\n", n, atomic.LoadInt32(&unsafeOpens))
}

func demoFactory() {
	fmt.Println("② 工厂：调用方只认 Store，不认 memStore")
	s := NewStore("mem")
	v, _ := s.Get("a")
	fmt.Printf("  NewStore(\"mem\").Get(\"a\") = %q\n", v)

	if _, err := Open("redis"); err != nil {
		fmt.Printf("  Open(\"redis\") 错误信息：%v\n", err)
	}
	fmt.Println()
}

func demoOptions() {
	fmt.Println("③ 建造者：不传就走默认值，传了就覆盖")
	c1 := NewClient(":9090")
	c2 := NewClient(":8080", WithTimeout(5_000_000_000), WithTLS(), WithTags("blue", "canary"))
	fmt.Printf("  默认：addr=%s timeout=%s retries=%d tls=%v tags=%v\n", c1.addr, c1.timeout, c1.retries, c1.tls, c1.tags)
	fmt.Printf("  传参：addr=%s timeout=%s retries=%d tls=%v tags=%v\n", c2.addr, c2.timeout, c2.retries, c2.tls, c2.tags)

	if _, err := NewBuilder("").Build(); err != nil {
		fmt.Printf("  Builder 集中校验：%v\n", err)
	}
	fmt.Println()
}

func demoClone() {
	fmt.Println("④ 原型：改克隆体，看原件有没有跟着变")
	s := newBase()
	sc := s.CloneShallow()
	sc.Tags[0] = "dev"
	sc.Meta["team"] = "growth"
	fmt.Printf("  浅拷贝后原对象：Tags=%v Meta=%v\n", s.Tags, s.Meta)

	d := newBase()
	dc := d.Clone()
	dc.Tags[0] = "canary"
	dc.Meta["team"] = "sre"
	fmt.Printf("  深拷贝后原对象：Tags=%v Meta=%v\n\n", d.Tags, d.Meta)
}

func demoDI() {
	fmt.Println("⑤ 依赖注入：同一份依赖，两种装配方式")
	// 构造函数注入：编译器盯着，少一个参数当场报错
	svc := NewOrderService(&stdoutLog{}, memRepo{"1": "order"})
	out, err := svc.Place("1")
	fmt.Printf("  构造函数注入：%v %v\n", out, err)

	// 容器装配：注册表错了，编译期无感，启动/运行时才报
	if _, err := newContainerOrderService(); err != nil {
		fmt.Printf("  容器装配失败：%v\n", err)
	}
}
