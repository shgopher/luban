//go:build linux

// 故意把 accept 队列上限设成 1，且不调用 accept，用来复现第三个 ACK 被丢。
package main

import (
	"flag"
	"fmt"
	"syscall"
	"time"
)

func main() {
	port := flag.Int("port", 18082, "监听端口")
	hold := flag.Int("hold", 12, "存活秒数")
	flag.Parse()

	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_STREAM, 0)
	if err != nil {
		panic(err)
	}
	defer syscall.Close(fd)
	if err := syscall.SetsockoptInt(fd, syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1); err != nil {
		panic(err)
	}
	sa := &syscall.SockaddrInet4{Port: *port}
	copy(sa.Addr[:], []byte{127, 0, 0, 1})
	if err := syscall.Bind(fd, sa); err != nil {
		panic(err)
	}
	// 内核实际队列上限 = min(backlog, net.core.somaxconn)；这里故意取 1。
	if err := syscall.Listen(fd, 1); err != nil {
		panic(err)
	}
	fmt.Printf("small backlog listener on 127.0.0.1:%d, backlog=1, hold=%ds\n", *port, *hold)
	time.Sleep(time.Duration(*hold) * time.Second)
}
