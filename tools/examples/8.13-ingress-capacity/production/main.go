// 生产版探针：在真实 Linux 上复现「入口故障先看症状」里的两个信号。
// mode=server  起一个监听服务（可设 backlog，可选是否 accept）
// mode=flood   并发建连，报成功/失败数与首个错误
// mode=files   连续打开文件直到 EMFILE，打印到几个文件失败（演示 ulimit -n 打满）
package main

import (
	"flag"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

func runServer(addr string, backlog int, doAccept bool) {
	// 显式控制 listen backlog：复现「accept 队列满、CPU 却很闲」的场景。
	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_STREAM, 0)
	if err != nil {
		fmt.Println("socket:", err)
		os.Exit(1)
	}
	defer syscall.Close(fd)
	if err := syscall.SetsockoptInt(fd, syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1); err != nil {
		fmt.Println("setsockopt:", err)
		os.Exit(1)
	}
	host, portStr, _ := net.SplitHostPort(addr)
	var port int
	fmt.Sscanf(portStr, "%d", &port)
	sa := &syscall.SockaddrInet4{Port: port}
	copy(sa.Addr[:], net.ParseIP(host).To4())
	if err := syscall.Bind(fd, sa); err != nil {
		fmt.Println("bind:", err)
		os.Exit(1)
	}
	if err := syscall.Listen(fd, backlog); err != nil {
		fmt.Println("listen:", err)
		os.Exit(1)
	}
	fmt.Printf("LISTEN %s backlog=%d accept=%v pid=%d\n", addr, backlog, doAccept, os.Getpid())
	if doAccept {
		for {
			cfd, _, err := syscall.Accept(fd)
			if err != nil {
				fmt.Println("accept:", err)
				continue
			}
			syscall.Close(cfd)
		}
	}
	// 不 accept：一直占着监听，让 accept 队列被填满。
	select {}
}

func runFlood(addr string, n int, timeout time.Duration) {
	var ok, fail int64
	errs := make(map[string]int)
	var mu sync.Mutex
	var wg sync.WaitGroup
	start := time.Now()
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, err := net.DialTimeout("tcp", addr, timeout)
			if err != nil {
				atomic.AddInt64(&fail, 1)
				mu.Lock()
				errs[err.Error()]++
				mu.Unlock()
				return
			}
			atomic.AddInt64(&ok, 1)
			c.Close()
		}()
	}
	wg.Wait()
	fmt.Printf("FLOOD addr=%s n=%d ok=%d fail=%d elapsed=%s\n", addr, n, ok, fail, time.Since(start).Round(time.Millisecond))
	for e, c := range errs {
		fmt.Printf("  err x%d: %s\n", c, e)
	}
}

func runFiles(dir string, limit int) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		fmt.Println("mkdir:", err)
		os.Exit(1)
	}
	files := make([]*os.File, 0, limit+16)
	for i := 0; i < limit+16; i++ {
		f, err := os.Create(filepath.Join(dir, fmt.Sprintf("f%04d", i)))
		if err != nil {
			fmt.Printf("FILES limit=%d 成功打开 %d 个，第 %d 个失败：%v\n", limit, len(files), i+1, err)
			for _, x := range files {
				x.Close()
			}
			return
		}
		files = append(files, f)
	}
	fmt.Printf("FILES limit=%d 成功打开 %d 个（未触及上限）\n", limit, len(files))
	for _, x := range files {
		x.Close()
	}
}

func main() {
	mode := flag.String("mode", "server", "server|flood|files")
	addr := flag.String("addr", "127.0.0.2:48013", "监听/目标地址")
	backlog := flag.Int("backlog", 1, "listen backlog")
	doAccept := flag.Bool("accept", false, "server 是否调用 accept")
	n := flag.Int("n", 40, "flood 并发数")
	timeoutMs := flag.Int("timeout-ms", 800, "flood 单连接超时(ms)")
	fileLimit := flag.Int("file-limit", 64, "files 尝试打开的文件数")
	fileDir := flag.String("file-dir", "/tmp/luban813-files", "files 目录")
	flag.Parse()

	switch *mode {
	case "server":
		runServer(*addr, *backlog, *doAccept)
	case "flood":
		runFlood(*addr, *n, time.Duration(*timeoutMs)*time.Millisecond)
	case "files":
		runFiles(*fileDir, *fileLimit)
	default:
		fmt.Println("unknown mode:", *mode)
		os.Exit(2)
	}
}
