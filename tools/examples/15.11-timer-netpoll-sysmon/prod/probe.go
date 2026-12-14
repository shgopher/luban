package main

import (
	"errors"
	"fmt"
	"net"
	"os"
	"runtime/pprof"
	"strings"
	"time"
)

func classify(err error) string {
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return "i/o timeout"
	}
	return err.Error()
}

func bucket(d time.Duration) string {
	if d < 50*time.Millisecond {
		return "lt50ms"
	}
	if d < 250*time.Millisecond {
		return "50to250ms"
	}
	return "ge250ms"
}

func main() {
	mode := "normal"
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Println("listen_err:", err)
		os.Exit(1)
	}
	defer ln.Close()

	done := make(chan string, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			done <- "accept_err=" + err.Error()
			return
		}
		defer c.Close()
		start := time.Now()
		// SetReadDeadline 是运行时 timer，不是内核 socket 超时。
		if err := c.SetReadDeadline(start.Add(250 * time.Millisecond)); err != nil {
			done <- "deadline_err=" + err.Error()
			return
		}
		buf := make([]byte, 16)
		n, err := c.Read(buf)
		d := time.Since(start)
		if err != nil {
			done <- fmt.Sprintf("read_err=%s elapsed_bucket=%s", classify(err), bucket(d))
			return
		}
		done <- fmt.Sprintf("read_ok=%dB payload=%s elapsed_bucket=%s", n, strings.TrimSpace(string(buf[:n])), bucket(d))
	}()

	c, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		fmt.Println("dial_err:", err)
		os.Exit(1)
	}
	switch mode {
	case "normal":
		time.Sleep(20 * time.Millisecond)
		c.Write([]byte("ping"))
	case "snapshot":
		time.Sleep(60 * time.Millisecond)
		// 把此刻所有 goroutine 的调用栈打出来，看 Read 停在哪个状态。
		pprof.Lookup("goroutine").WriteTo(os.Stdout, 2)
		c.Write([]byte("ping"))
	case "timeout":
		// 不发字节，也不关连接：让服务端的 deadline 自己到期。
	case "eof":
		c.Close() // 不发字节直接关，制造对端 EOF。
	}
	res := <-done // 保持客户端连接打开，让 timeout 模式真的等到 deadline
	c.Close()
	fmt.Println("mode=" + mode + " " + res)
}
