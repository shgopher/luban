//go:build linux

// 11.8 生产版第一幕：在真 Linux 上量三种"起执行单元"和一次 epoll 注册的成本。
// Go 运行时不把 goroutine 一一映射成 OS 线程，量 pthread_create 这一处用 cgo 调 pthread，
// 这是"目标 API 只由 C 库提供"的例外；其余全部是 Go 标准库。
package main

/*
#include <pthread.h>
#include <stdlib.h>
static void* noop(void* p) { (void)p; return 0; }
static int make_threads(int n) {
    pthread_t *t = (pthread_t*)malloc(sizeof(pthread_t) * (size_t)n);
    for (int i = 0; i < n; i++) pthread_create(&t[i], 0, noop, 0);
    for (int i = 0; i < n; i++) pthread_join(t[i], 0);
    free(t);
    return 0;
}
*/
import "C"

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"
)

func main() {
	const n = 200

	// 1) 起一个短命进程：Go 的 os/exec 在 Linux 上走 clone+exec。
	t0 := time.Now()
	for i := 0; i < n; i++ {
		cmd := exec.Command("/bin/true")
		if err := cmd.Run(); err != nil {
			fmt.Println("process error:", err)
			os.Exit(1)
		}
	}
	proc := time.Since(t0)
	fmt.Printf("process n=%d total_ns=%d per_ns=%d\n", n, proc.Nanoseconds(), proc.Nanoseconds()/n)

	// 2) 起一个 OS 线程：pthread_create + pthread_join。
	t1 := time.Now()
	C.make_threads(C.int(n))
	thr := time.Since(t1)
	fmt.Printf("thread  n=%d total_ns=%d per_ns=%d\n", n, thr.Nanoseconds(), thr.Nanoseconds()/n)

	// 3) epoll 注册 fd：每个连接一个管道读端，注册进同一个 epoll 实例。
	epfd, err := syscall.EpollCreate1(0)
	if err != nil {
		fmt.Println("epoll_create1 error:", err)
		os.Exit(1)
	}
	defer syscall.Close(epfd)

	var fds []int
	for i := 0; i < n; i++ {
		r, w, err := os.Pipe()
		if err != nil {
			fmt.Println("pipe error:", err)
			os.Exit(1)
		}
		_ = r
		fds = append(fds, int(r.Fd()), int(w.Fd()))
	}
	t2 := time.Now()
	for i := 0; i < n; i++ {
		fd := fds[i*2]
		ev := &syscall.EpollEvent{Events: syscall.EPOLLIN, Fd: int32(fd)}
		if err := syscall.EpollCtl(epfd, syscall.EPOLL_CTL_ADD, fd, ev); err != nil {
			fmt.Println("epoll_ctl error:", err)
			os.Exit(1)
		}
	}
	reg := time.Since(t2)
	fmt.Printf("epoll_add n=%d total_ns=%d per_ns=%d\n", n, reg.Nanoseconds(), reg.Nanoseconds()/n)

	// 4) 事件循环空转：timeout=0，立即返回。
	t3 := time.Now()
	for i := 0; i < n; i++ {
		events := make([]syscall.EpollEvent, 16)
		if _, err := syscall.EpollWait(epfd, events, 0); err != nil {
			fmt.Println("epoll_wait error:", err)
			os.Exit(1)
		}
	}
	wait := time.Since(t3)
	fmt.Printf("epoll_wait n=%d total_ns=%d per_ns=%d\n", n, wait.Nanoseconds(), wait.Nanoseconds()/n)

	for _, fd := range fds {
		syscall.Close(fd)
	}
}
