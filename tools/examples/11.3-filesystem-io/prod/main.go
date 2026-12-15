//go:build linux

// 真实 syscall 演示：缓冲写、批量 fsync、O_DIRECT 未对齐、写满设备。
// 只在 Linux 上编译；所有输出由固定 12 条 4KiB 记录推出，不依赖时间。
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

const records = 12
const recordBytes = 4096
const batch = 5

func must(err error) {
	if err != nil {
		fmt.Println("unexpected error:", err)
		os.Exit(9)
	}
}

func dataFile(workdir, name string) string {
	return filepath.Join(workdir, name)
}

func buffered(workdir string, sync bool) {
	path := dataFile(workdir, "io-demo.dat")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0600)
	must(err)
	buf := make([]byte, recordBytes)
	for i := range buf {
		buf[i] = byte('a' + i%26)
	}
	fsyncs := 0
	for i := 0; i < records; i++ {
		n, err := f.Write(buf)
		must(err)
		if n != recordBytes {
			fmt.Println("short write:", n)
			os.Exit(9)
		}
		if sync && (i+1)%batch == 0 {
			must(f.Sync())
			fsyncs++
		}
	}
	if sync && records%batch != 0 {
		must(f.Sync())
		fsyncs++
	}
	st, err := f.Stat()
	must(err)
	must(f.Close())
	mode := "buffered"
	if sync {
		mode = "synced-batch5"
	}
	fmt.Printf("mode=%s writes=%d bytes=%d fsync=%d file-size=%d exit=0\n",
		mode, records, records*recordBytes, fsyncs, st.Size())
}

func directUnaligned(workdir string) {
	path := dataFile(workdir, "direct-unaligned.dat")
	fd, err := syscall.Open(path, syscall.O_CREAT|syscall.O_RDWR|syscall.O_TRUNC|syscall.O_DIRECT, 0600)
	must(err)
	defer syscall.Close(fd)
	_, err = syscall.Write(fd, []byte("x")) // 100 字节以下、地址也没对齐
	if errors.Is(err, syscall.EINVAL) {
		fmt.Println("mode=direct-unaligned errno=EINVAL msg=invalid argument exit=3")
		os.Exit(3)
	}
	fmt.Println("mode=direct-unaligned unexpected result:", err)
	os.Exit(9)
}

func devFull() {
	fd, err := syscall.Open("/dev/full", syscall.O_WRONLY, 0)
	must(err)
	defer syscall.Close(fd)
	_, err = syscall.Write(fd, []byte("x"))
	if errors.Is(err, syscall.ENOSPC) {
		fmt.Println("mode=dev-full errno=ENOSPC msg=no space left on device exit=3")
		os.Exit(3)
	}
	fmt.Println("mode=dev-full unexpected result:", err)
	os.Exit(9)
}

func scheduler(dev string) {
	b, err := os.ReadFile("/sys/block/" + dev + "/queue/scheduler")
	must(err)
	fmt.Printf("scheduler=%s\n", string(b[:len(b)-1]))
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("usage: io-prog <buffered|synced|direct|full|scheduler> [workdir] [dev]")
		os.Exit(2)
	}
	workdir := "."
	dev := "loop0"
	if len(os.Args) > 2 {
		workdir = os.Args[2]
	}
	if len(os.Args) > 3 {
		dev = os.Args[3]
	}
	switch os.Args[1] {
	case "buffered":
		buffered(workdir, false)
	case "synced":
		buffered(workdir, true)
	case "direct":
		directUnaligned(workdir)
	case "full":
		devFull()
	case "scheduler":
		scheduler(dev)
	default:
		fmt.Println("unknown mode:", os.Args[1])
		os.Exit(2)
	}
}
