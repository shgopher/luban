// 生产版辅助程序：server 用 syscall.Listen(fd, 1) 起一个 accept 队列长度为 1 的监听，
// client 连续建连但不读，用来让 TcpExtListenOverflows 真实增长。
// 两端都不 accept，模拟「应用卡住」的监听队列。
package main

import (
	"flag"
	"fmt"
	"net"
	"syscall"
	"time"
)

func main() {
	mode := flag.String("mode", "server", "server / client")
	port := flag.Int("port", 9103, "listen port")
	flag.Parse()
	if *mode == "server" {
		fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
		if err != nil {
			panic(err)
		}
		defer syscall.Close(fd)
		_ = syscall.SetsockoptInt(fd, syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)
		sa := &syscall.SockaddrInet4{Port: *port}
		copy(sa.Addr[:], []byte{127, 0, 0, 1})
		if err := syscall.Bind(fd, sa); err != nil {
			panic(err)
		}
		if err := syscall.Listen(fd, 1); err != nil {
			panic(err)
		}
		fmt.Println("listening backlog=1")
		time.Sleep(12 * time.Second)
		return
	}
	ok, fail := 0, 0
	for i := 0; i < 60; i++ {
		c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", *port), 200*time.Millisecond)
		if err != nil {
			fail++
			continue
		}
		ok++
		_ = c.Close()
	}
	fmt.Printf("connect_ok %d connect_fail %d\n", ok, fail)
}
