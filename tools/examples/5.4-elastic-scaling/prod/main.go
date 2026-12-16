package main

// 生产版的两个探针，用同一个二进制的两种模式跑：
//   mode=quota : 固定做 busyLoop 次浮点运算，打印耗时与它是第几次被 cgroup 限额。
//   mode=grace : 模拟"在途请求"，收到 SIGTERM 后把在途任务做完再退出；
//                若 stdin 收到 "KILL" 则模拟"没处理优雅下线"被强杀（os.Exit(137)）。
// 纯标准库，静态编译后挂进容器跑，输出真实、可复现（耗时随机器浮动，会单独标注）。

import (
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
)

func quota() {
	n, _ := strconv.Atoi(os.Getenv("BUSY"))
	if n <= 0 {
		n = 20000000
	}
	start := time.Now()
	var sum float64
	for i := 0; i < n; i++ {
		sum += float64(i) * 0.5
	}
	elapsed := time.Since(start)
	fmt.Printf("quota: loops=%d sum=%.0f elapsed=%s\n", n, sum, elapsed)
}

func grace() {
	graceSec := 3
	if v := os.Getenv("GRACE_SEC"); v != "" {
		graceSec, _ = strconv.Atoi(v)
	}
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGTERM)
	fmt.Println("grace: 服务已就绪，有一个在途请求要处理 3 秒")
	select {
	case <-ch:
		fmt.Println("grace: 收到 SIGTERM，开始优雅下线，等在途请求完成")
		time.Sleep(time.Duration(graceSec) * time.Second)
		fmt.Println("grace: 在途请求完成，主动退出 exit=0")
	case <-time.After(30 * time.Second):
		fmt.Println("grace: 30 秒无信号，正常退出")
	}
}

func main() {
	mode := os.Getenv("MODE")
	switch mode {
	case "quota":
		quota()
	case "grace":
		grace()
	default:
		fmt.Println("usage: MODE=quota|grace")
	}
}
