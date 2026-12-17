// 原理版：用真实 net/http 与真实 SIGTERM 看清 [0, D] 窗口。
// 时间按比例缩到毫秒：生产里 D 是秒级，这里 250ms 就能看完。
package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	dWait      = 250 * time.Millisecond // 摘除延迟 D：SIGTERM 后继续服务的时长
	sigAt      = 60 * time.Millisecond  // SIGTERM 到达时刻（此时前 2 个请求在途）
	handlerDur = 100 * time.Millisecond // 每个请求的处理耗时
	reqGap     = 50 * time.Millisecond  // 每 50ms 来一个请求
	reqCount   = 6                      // t=0,50,100,150,200,250ms
)

type result struct {
	mode     string
	ok, fail int
	reasons  map[string]int
}

func run(mode string) result {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/work", func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(handlerDur)
		fmt.Fprint(w, "ok")
	})
	srv := &http.Server{Handler: mux}
	go srv.Serve(ln)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM)
	defer signal.Stop(sigCh)

	start := time.Now()
	done := make(chan struct{})

	// 模拟平台发来的 SIGTERM：真实信号，不是直接调函数。
	go func() {
		time.Sleep(sigAt)
		syscall.Kill(os.Getpid(), syscall.SIGTERM)
	}()

	go func() {
		<-sigCh
		if mode == "naive" {
			srv.Close() // 立刻关 listener 和活跃连接，等同进程直接退出
		} else {
			time.Sleep(dWait) // ① 等摘除：这 D 毫秒里继续正常服务
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			srv.Shutdown(ctx) // ② 停收新连接 ③ 排空在途
		}
		close(done)
	}()

	client := &http.Client{
		Timeout:   time.Second,
		Transport: &http.Transport{DisableKeepAlives: true},
	}
	res := result{mode: mode, reasons: map[string]int{}}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for i := 0; i < reqCount; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			time.Sleep(time.Until(start.Add(time.Duration(i) * reqGap)))
			resp, err := client.Get("http://" + ln.Addr().String() + "/work")
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				defer resp.Body.Close()
				if resp.StatusCode == 200 {
					res.ok++
					return
				}
				res.fail++
				res.reasons[fmt.Sprintf("HTTP %d", resp.StatusCode)]++
				return
			}
			res.fail++
			msg := err.Error()
			switch {
			case strings.Contains(msg, "connection refused"):
				res.reasons["connection refused"]++
			case strings.Contains(msg, "EOF"):
				res.reasons["EOF"]++
			default:
				res.reasons[msg]++
			}
		}(i)
	}
	wg.Wait()
	<-done
	return res
}

func main() {
	fmt.Println("原理版：真实 net/http + SIGTERM（时间缩到毫秒）")
	fmt.Println("输入：6 个请求 t=0..250ms 每 50ms 一个；每个处理 100ms；SIGTERM 在 t=60ms；D=250ms")
	fmt.Println()
	fmt.Printf("%-12s %-4s %-4s %-4s %s\n", "模式", "请求", "成功", "失败", "失败构成")
	for _, mode := range []string{"naive", "graceful"} {
		r := run(mode)
		name := "立即退出"
		if mode == "graceful" {
			name = "等摘除+排空"
		}
		keys := make([]string, 0, len(r.reasons))
		for k := range r.reasons {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			parts = append(parts, fmt.Sprintf("%s=%d", k, r.reasons[k]))
		}
		reason := "-"
		if len(parts) > 0 {
			reason = strings.Join(parts, ", ")
		}
		fmt.Printf("%-12s %-4d %-4d %-4d %s\n", name, r.ok+r.fail, r.ok, r.fail, reason)
	}
	fmt.Println()
	fmt.Println("读法：立即退出时，[0,60ms) 内进来的 2 个在途请求被掐断（EOF），")
	fmt.Println("之后 4 个连不上已关闭的 listener（connection refused）；")
	fmt.Println("等摘除 250ms 后停收，最后 1 个请求在 350ms 完成，Shutdown 只多等了 40ms。")
}
