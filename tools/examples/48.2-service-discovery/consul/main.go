package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"time"
)

var (
	start   = time.Now()
	logMu   sync.Mutex
	consulC = flag.String("consul", "consul", "consul 二进制路径（1.20.6）")
	httpP   = flag.Int("http-port", 8500, "Consul HTTP 端口")
	fast    = flag.Bool("fast", false, "跳过 1 分钟宽限等待（只为快速验证脚本，不用于取数）")
	trap    = flag.Bool("trap", false, "只跑重注册陷阱的对照实验（约 2 分钟）")
)

func logf(format string, a ...any) {
	logMu.Lock()
	defer logMu.Unlock()
	fmt.Printf("[%6.1fs] ", time.Since(start).Seconds())
	fmt.Printf(format+"\n", a...)
}

func waitUntil(what string, timeout, every time.Duration, cond func() (bool, string)) time.Duration {
	t0 := time.Now()
	for time.Since(t0) < timeout {
		ok, detail := cond()
		if ok {
			d := time.Since(t0)
			logf("%s：%s（等了 %.1fs）", what, detail, d.Seconds())
			return d
		}
		time.Sleep(every)
	}
	logf("%s：超时 %.0fs 未达成", what, timeout.Seconds())
	return -1
}

func main() {
	flag.Parse()
	addr := fmt.Sprintf("127.0.0.1:%d", *httpP)

	agent := exec.Command(*consulC, "agent", "-dev", "-client=127.0.0.1",
		fmt.Sprintf("-http-port=%d", *httpP))
	logPath := "/tmp/48.2-consul-agent.log"
	lf, _ := os.Create(logPath)
	fmt.Printf("Consul agent 日志：%s\n", logPath)
	agent.Stdout, agent.Stderr = lf, lf
	if err := agent.Start(); err != nil {
		fmt.Println("起不来 consul：", err)
		os.Exit(1)
	}
	defer func() {
		if agent.Process != nil {
			agent.Process.Kill()
		}
	}()

	api := newConsulAPI("http://" + addr)
	waitUntil("Consul 就绪", 20*time.Second, 100*time.Millisecond, func() (bool, string) {
		_, _, err := api.passingList("order-api", 0, time.Second)
		if err != nil {
			return false, ""
		}
		return true, "leader 已选出，HTTP API 可用"
	})
	if *trap {
		runReRegisterTrap(api)
		return
	}

	// 三个实例：.11 .12 健康，.13 稍后生病
	ps := []*provider{newProvider(18081), newProvider(18082), newProvider(18083)}
	ids := []string{"order-api-1", "order-api-2", "order-api-3"}
	for _, p := range ps {
		if err := p.start(); err != nil {
			fmt.Println("实例起不来：", err)
			os.Exit(1)
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cons := newConsumer(api, logf)
	go cons.watch(ctx)

	// 自注册 + 重试：只在"上一次没成功"时才重试。
	// 千万别每 N 秒无条件重注册一次：重复注册会把健康检查的 critical 计时清零，
	// DeregisterCriticalServiceAfter 永远不会触发（-trap 模式实测）。
	for i, p := range ps {
		go func(i int, p *provider) {
			ok := false
			for {
				if api.ping() != nil { // 注册中心断了：等它回来，回来就补注册
					ok = false
				}
				if !ok {
					ok = api.register(p.registration(ids[i], "order-api")) == nil
				}
				time.Sleep(2 * time.Second)
			}
		}(i, p)
	}

	fmt.Println("\n=== S1：三个实例注册，消费者用阻塞查询拿到列表 ===")
	waitUntil("消费者首次拿到完整列表", 15*time.Second, 50*time.Millisecond, func() (bool, string) {
		l, _, _ := cons.current()
		return len(l) == 3, fmt.Sprintf("%v", l)
	})

	fmt.Println("\n=== S2：扩容一个实例 .14；再把它下线（发布回滚） ===")
	p4 := newProvider(18084)
	p4.start()
	api.register(p4.registration("order-api-canary", "order-api"))
	waitUntil("消费者看到第 4 个实例", 15*time.Second, 20*time.Millisecond, func() (bool, string) {
		l, _, _ := cons.current()
		return len(l) == 4, fmt.Sprintf("%d 个实例", len(l))
	})
	api.deregister("order-api-canary")
	waitUntil("消费者看到它被摘掉", 15*time.Second, 20*time.Millisecond, func() (bool, string) {
		l, _, _ := cons.current()
		return len(l) == 3, fmt.Sprintf("%d 个实例", len(l))
	})
	p4.stop()

	fmt.Println("\n=== S3：.13 的依赖挂了（/healthz 500），观察 critical → 摘除 ===")
	sick := ps[2]
	sick.setHealthy(false)
	t0 := time.Now()
	waitUntil("健康检查翻成 critical", 20*time.Second, 200*time.Millisecond, func() (bool, string) {
		st, _ := api.checkStatus("order-api")
		if st != "passing" {
			return true, "status=" + st + fmt.Sprintf("（发现失联用了 %.1fs）", time.Since(t0).Seconds())
		}
		return false, ""
	})
	waitUntil("消费端列表里不再有它（passing=1 过滤）", 20*time.Second, 100*time.Millisecond, func() (bool, string) {
		l, _, _ := cons.current()
		return len(l) == 2, fmt.Sprintf("%v", l)
	})
	if !*fast {
		waitUntil("目录里也不再有它（宽限 1m 到期）", 180*time.Second, 500*time.Millisecond, func() (bool, string) {
			c, err := api.catalogList("order-api")
			if err != nil {
				return false, ""
			}
			return len(c) == 2, fmt.Sprintf("catalog=%v（距生病共 %.1fs）", c, time.Since(t0).Seconds())
		})
	}

	fmt.Println("\n=== S4：注册中心挂掉，同时 .11 的依赖也挂了 ===")
	agent.Process.Kill()
	agent.Wait()
	killAt := time.Now()
	ps[0].setHealthy(false) // 控制面挂了的同时，数据面又死了一个实例：缓存里的"活实例"其实是死的
	time.Sleep(200 * time.Millisecond)

	// 15 秒负载，每秒 20 次，按 5 秒窗口统计
	var seq int
	leak := true
	for w := 0; w < 3; w++ {
		var ok, fail int
		tick := time.NewTicker(50 * time.Millisecond)
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			<-tick.C
			seq++
			a := cons.pick(seq)
			if a == "" {
				fail++
				continue
			}
			err := cons.call(ctx, a)
			cons.report(a, err)
			if err != nil {
				fail++
				if leak {
					l, stale, _ := cons.current()
					logf("打到已死实例 %s：%v（缓存 %d 个，陈旧 %.0fs）", a, err, len(l), stale.Seconds())
					leak = false
				}
			} else {
				ok++
			}
		}
		tick.Stop()
		l, stale, _ := cons.current()
		logf("第 %d 个 5s 窗口：成功 %d / 失败 %d；缓存 %d 个实例，陈旧 %.0fs，被雪藏 %v",
			w+1, ok, fail, len(l), stale.Seconds(), cons.injected())
	}

	fmt.Println("\n=== S5：注册中心恢复，消费者 rewatch + 实例自动补注册 ===")
	agent = exec.Command(*consulC, "agent", "-dev", "-client=127.0.0.1",
		fmt.Sprintf("-http-port=%d", *httpP))
	agent.Stdout, agent.Stderr = lf, lf
	if err := agent.Start(); err != nil {
		fmt.Println("重启失败：", err)
		os.Exit(1)
	}
	ps[0].setHealthy(true) // 依赖恢复，实例自己会随健康检查重新进入列表
	restartAt := time.Now()
	waitUntil("消费端重新拿到健康实例", 30*time.Second, 200*time.Millisecond, func() (bool, string) {
		l, _, _ := cons.current()
		return len(l) == 2 && cons.fresh(restartAt), fmt.Sprintf("%v（.11 已恢复，.13 仍在生病）", l)
	})
	logf("注册中心不可用总时长 %.1fs", time.Since(killAt).Seconds())

	fmt.Println("\n=== S6：.13 修好（/healthz 200），观察恢复 ===")
	sick.setHealthy(true)
	waitUntil("消费者重新选中它", 30*time.Second, 200*time.Millisecond, func() (bool, string) {
		l, _, _ := cons.current()
		return len(l) == 3, fmt.Sprintf("%v", l)
	})

	fmt.Println("\n=== 汇总 ===")
	for _, p := range ps {
		logf("实例 %s 共收到业务请求 %d 次", p, p.hits.Load())
	}
}

// runReRegisterTrap 验证一个很常见的坑：定时无条件重注册，会把 critical 计时清零。
// 对照组只注册一次，1 分钟后会被 DeregisterCriticalServiceAfter 摘掉；
// 实验组每 10s 重注册一次，同样的配置永远摘不掉。
func runReRegisterTrap(api *consulAPI) {
	body := func(id string, port int) map[string]any {
		return map[string]any{
			"ID": id, "Name": "trap-svc", "Address": "127.0.0.1", "Port": port,
			"Check": map[string]any{
				"TCP":                            fmt.Sprintf("127.0.0.1:%d", port),
				"Interval":                       "5s",
				"Timeout":                        "2s",
				"DeregisterCriticalServiceAfter": "1m",
			},
		}
	}
	api.register(body("ctrl", 19991)) // 对照组：只注册一次
	api.register(body("exp", 19992))  // 实验组：每 10s 重注册
	t0 := time.Now()
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-done:
				return
			case <-time.After(10 * time.Second):
				api.register(body("exp", 19992))
			}
		}
	}()
	for i := 0; i < 26; i++ {
		time.Sleep(5 * time.Second)
		c, _ := api.catalogList("trap-svc")
		var ctrl, exp bool
		for _, a := range c {
			if a == "127.0.0.1:19991" {
				ctrl = true
			}
			if a == "127.0.0.1:19992" {
				exp = true
			}
		}
		logf("t=%3.0fs 对照组（注册一次）在目录里=%v  实验组（每 10s 重注册）在目录里=%v",
			time.Since(t0).Seconds(), ctrl, exp)
		if !ctrl && !exp {
			break
		}
		if time.Since(t0) > 120*time.Second && ctrl == false {
			break
		}
	}
	close(done)
}
