package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"strconv"
	"time"
)

// addOne 是单体里最普通的进程内函数调用，用来做延迟基线。
func addOne(x int) int { return x + 1 }

// bench 只量两件事：进程内函数调用，与本机 loopback 上的 HTTP 调用。
func bench() {
	const N = 20000

	start := time.Now()
	s := 0
	for i := 0; i < N; i++ {
		s += addOne(i)
	}
	inProcNs := float64(time.Since(start).Nanoseconds()) / float64(N)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "ok")
	}))
	defer srv.Close()

	client := &http.Client{} // 默认 Transport 复用连接，相当于带连接池的 RPC
	lat := make([]time.Duration, 0, N)
	for i := 0; i < N; i++ {
		t0 := time.Now()
		resp, err := client.Get(srv.URL)
		if err != nil {
			panic(err)
		}
		resp.Body.Close()
		lat = append(lat, time.Since(t0))
	}
	sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
	p50 := lat[N/2]
	p99 := lat[N*99/100]

	fmt.Printf("进程内调用   %8.2f ns/次（累加和 %d，防止循环被编译器优化掉）\n", inProcNs, s)
	fmt.Printf("HTTP 调用    p50=%8v  p99=%8v\n", p50, p99)
	fmt.Printf("p50 倍数     %.0f×\n", float64(p50.Nanoseconds())/inProcNs)
	fmt.Printf("p99 倍数     %.0f×\n", float64(p99.Nanoseconds())/inProcNs)
	fmt.Println("（本机 loopback，不含跨机网络与序列化；跨机还要再加一个网络往返）")
}

// server 是一个真实监听 127.0.0.1 的进程；delay 参数用来制造慢调用。
func server(port string) {
	mux := http.NewServeMux()
	mux.HandleFunc("/pay", func(w http.ResponseWriter, r *http.Request) {
		if d := r.URL.Query().Get("delay"); d != "" {
			if ms, err := strconv.Atoi(d); err == nil && ms > 0 {
				time.Sleep(time.Duration(ms) * time.Millisecond)
			}
		}
		fmt.Fprintln(w, "paid")
	})
	fmt.Printf("支付服务已启动：http://127.0.0.1:%s/pay\n", port)
	if err := http.ListenAndServe("127.0.0.1:"+port, mux); err != nil {
		fmt.Fprintln(os.Stderr, "服务退出:", err)
		os.Exit(1)
	}
}

// client 用 context 设超时；超时与拒连都打印真实错误，不吞掉。
func client(target string, timeoutMS int) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeoutMS)*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		fmt.Println("构造请求失败:", err)
		return
	}
	t0 := time.Now()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fmt.Printf("调用失败：%v（用时 %v）\n", err, time.Since(t0))
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	fmt.Printf("调用成功：status=%d body=%q 用时 %v\n", resp.StatusCode, string(body), time.Since(t0))
}

func main() {
	mode := flag.String("mode", "bench", "bench | server | client | inproc")
	port := flag.String("port", "38081", "server listen port")
	target := flag.String("target", "http://127.0.0.1:38081/pay", "client target URL")
	timeoutMS := flag.Int("timeout", 2000, "client timeout in milliseconds")
	flag.Parse()

	switch *mode {
	case "bench":
		bench()
	case "server":
		server(*port)
	case "client":
		client(*target, *timeoutMS)
	case "inproc":
		fmt.Printf("进程内调用 addOne(41)=%d；不经过网络，没有拒连/超时这两条失败路径\n", addOne(41))
	default:
		fmt.Println("未知 mode:", *mode)
		os.Exit(2)
	}
}
