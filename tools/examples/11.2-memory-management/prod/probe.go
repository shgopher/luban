// 11.2 生产版探针：在真实 Linux 里量 RSS / minor fault，并制造 ENOMEM 与 cgroup OOM 两条失败路径。
package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
)

const page = 4096

func atoi(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return -1
	}
	return n
}

func rssPages() int {
	b, err := os.ReadFile("/proc/self/statm")
	if err != nil {
		return -1
	}
	f := strings.Fields(string(b))
	if len(f) < 2 {
		return -1
	}
	return atoi(f[1])
}

func faults() (int, int) {
	b, err := os.ReadFile("/proc/self/stat")
	if err != nil {
		return -1, -1
	}
	i := strings.LastIndex(string(b), ")")
	if i < 0 {
		return -1, -1
	}
	f := strings.Fields(string(b[i+1:]))
	if len(f) < 10 {
		return -1, -1
	}
	return atoi(f[7]), atoi(f[9]) // /proc/self/stat 第 10、12 字段
}

func yesNo(ok bool) string {
	if ok {
		return "yes"
	}
	return "no"
}

func anonMap(n int) ([]byte, error) {
	return syscall.Mmap(-1, 0, n, syscall.PROT_READ|syscall.PROT_WRITE,
		syscall.MAP_PRIVATE|syscall.MAP_ANONYMOUS)
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("usage: probe map|bad|oom")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "map":
		const pages = 2048 // 8MiB / 4KiB
		r0 := rssPages()
		m0, _ := faults()
		b, err := anonMap(pages * page)
		if err != nil {
			fmt.Printf("map_error=%v\n", err)
			os.Exit(3)
		}
		// 关掉透明大页，保证 8MiB 落在 2048 个 4KiB 页上，minor fault 数可与手账对齐。
		_ = syscall.Madvise(b, syscall.MADV_NOHUGEPAGE)
		for i := 0; i < len(b); i += page {
			b[i] = byte(i & 0xff)
		}
		r1 := rssPages()
		m1, _ := faults()
		fmt.Printf("map_pages=%d map_ok=yes\n", pages)
		fmt.Printf("rss_delta_ge_pages=%s\n", yesNo(r1-r0 >= pages))
		fmt.Printf("minor_fault_delta_ge_pages=%s\n", yesNo(m1-m0 >= pages))
		_ = syscall.Munmap(b)
	case "bad":
		_, err := anonMap(1 << 62) // 地址空间上限之外；不触碰，不会 OOM
		if err == syscall.ENOMEM {
			fmt.Println("bad_mmap_err=ENOMEM")
			return
		}
		fmt.Printf("bad_mmap_err=%v\n", err)
		os.Exit(4)
	case "oom":
		b, err := anonMap(128 << 20) // 超过容器 64MiB 限额；逐页写入触发 cgroup OOM
		if err != nil {
			fmt.Printf("oom_map_error=%v\n", err)
			os.Exit(5)
		}
		_ = syscall.Madvise(b, syscall.MADV_NOHUGEPAGE)
		for i := 0; i < len(b); i += page {
			b[i] = 1
		}
		fmt.Println("oom_status=unexpected-survived")
		os.Exit(6)
	default:
		fmt.Println("usage: probe map|bad|oom")
		os.Exit(2)
	}
}
