package main

// 生产版基准：两个真实进程（父进程计时，子进程做对端）。
// 与旧版 ipcbench 的区别：每次运行使用带 PID 的独立 socket / shm 路径，
// 程序不删除任何已有文件，实验残留留在各自目录里供复核。

import (
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"sort"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var (
	kind  = flag.String("kind", "pipe", "pipe|unix|tcp|shm")
	mode  = flag.String("mode", "lat", "lat|tput|crash")
	size  = flag.Int("size", 1, "消息字节数")
	n     = flag.Int("n", 2000, "往返次数 / 消息数")
	child = flag.Bool("child", false, "子进程模式（内部使用）")
	addr  = flag.String("addr", "", "子进程连接地址（内部使用）")
	die   = flag.Bool("die", false, "子进程收到后立刻退出（crash 模式）")
)

func main() {
	flag.Parse()
	if *child {
		childMain()
		return
	}
	if *mode == "crash" {
		crashMode()
		return
	}
	start := time.Now()
	if *mode == "lat" {
		report(latency())
		return
	}
	bytes := throughput()
	elapsed := time.Since(start).Seconds()
	fmt.Printf("kind=%s size=%d n=%d bytes=%d elapsed=%.3fs tput=%.1f MB/s\n",
		*kind, *size, *n, bytes, elapsed, float64(bytes)/elapsed/1e6)
}

func report(ds []time.Duration) {
	sort.Slice(ds, func(i, j int) bool { return ds[i] < ds[j] })
	q := func(f float64) time.Duration {
		i := int(float64(len(ds)) * f)
		if i >= len(ds) {
			i = len(ds) - 1
		}
		return ds[i]
	}
	var sum time.Duration
	for _, d := range ds {
		sum += d
	}
	fmt.Printf("kind=%s size=%d n=%d mean=%s p50=%s p90=%s p99=%s\n",
		*kind, *size, len(ds), sum/time.Duration(len(ds)), q(0.5), q(0.9), q(0.99))
}

type peer struct {
	rw  io.ReadWriter
	c   net.Conn
	cmd *exec.Cmd
	m   []byte
}

func (p *peer) stop() {
	if p.cmd != nil && p.cmd.Process != nil {
		_ = p.cmd.Process.Kill()
		_ = p.cmd.Wait()
	}
	if p.c != nil {
		_ = p.c.Close()
	}
}

func (p *peer) write(b []byte) {
	var err error
	if p.c != nil {
		_, err = p.c.Write(b)
	} else {
		_, err = p.rw.Write(b)
	}
	must(err)
}

func (p *peer) read(b []byte) {
	if p.c != nil {
		_, err := io.ReadFull(p.c, b)
		must(err)
		return
	}
	_, err := io.ReadFull(p.rw, b)
	must(err)
}

func shmPath() string {
	return fmt.Sprintf("/dev/shm/luban1113-%d", os.Getpid())
}

func startPeer() *peer {
	p := &peer{}
	common := []string{"-child", "-kind", *kind, "-mode", *mode, "-size", fmt.Sprint(*size)}
	switch *kind {
	case "pipe":
		prA, pwA, err := os.Pipe()
		must(err)
		prB, pwB, err := os.Pipe()
		must(err)
		cmd := exec.Command(os.Args[0], common...)
		cmd.Stdin = prA
		cmd.Stdout = pwB
		cmd.Stderr = os.Stderr
		must(cmd.Start())
		_ = prA.Close()
		_ = pwB.Close()
		p.rw = &both{r: prB, w: pwA}
		p.cmd = cmd
	case "unix", "tcp":
		path := fmt.Sprintf("/tmp/luban1113-%d.sock", os.Getpid())
		var ln net.Listener
		var err error
		if *kind == "unix" {
			ln, err = net.Listen("unix", path)
			path = ln.Addr().String()
		} else {
			ln, err = net.Listen("tcp", "127.0.0.1:0")
			path = ln.Addr().String()
		}
		must(err)
		cmd := exec.Command(os.Args[0], append(common, "-addr", path)...)
		cmd.Stderr = os.Stderr
		must(cmd.Start())
		c, err := ln.Accept()
		must(err)
		_ = ln.Close()
		p.c = c
		p.cmd = cmd
	case "shm":
		f, err := os.OpenFile(shmPath(), os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
		must(err)
		must(f.Truncate(int64(8 + *size)))
		must(f.Close())
		cmd := exec.Command(os.Args[0], append(common, "-addr", shmPath())...)
		cmd.Stderr = os.Stderr
		must(cmd.Start())
		p.m = openShm(shmPath(), *size)
		p.cmd = cmd
	default:
		fmt.Fprintln(os.Stderr, "unknown kind:", *kind)
		os.Exit(2)
	}
	return p
}

type both struct{ r, w *os.File }

func (b *both) Read(p []byte) (int, error)  { return b.r.Read(p) }
func (b *both) Write(p []byte) (int, error) { return b.w.Write(p) }

func openShm(path string, size int) []byte {
	f, err := os.OpenFile(path, os.O_RDWR, 0600)
	must(err)
	m, err := syscall.Mmap(int(f.Fd()), 0, 8+size, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
	must(err)
	must(f.Close())
	return m
}

func latency() []time.Duration {
	msg := make([]byte, *size)
	buf := make([]byte, *size)
	ds := make([]time.Duration, 0, *n)
	p := startPeer()
	defer p.stop()

	if *kind == "shm" {
		seq := (*uint32)(unsafe.Pointer(&p.m[0]))
		ack := (*uint32)(unsafe.Pointer(&p.m[4]))
		data := p.m[8:]
		warm := 20
		for i := 1; i <= warm; i++ {
			data[0] = byte(i)
			atomic.StoreUint32(seq, uint32(i))
			for atomic.LoadUint32(ack) != uint32(i) {
			}
		}
		for i := warm + 1; i <= *n+warm; i++ {
			t0 := time.Now()
			data[0] = byte(i)
			atomic.StoreUint32(seq, uint32(i))
			for atomic.LoadUint32(ack) != uint32(i) {
			}
			ds = append(ds, time.Since(t0))
		}
		return ds
	}
	for i := 0; i < *n; i++ {
		t0 := time.Now()
		p.write(msg)
		p.read(buf)
		ds = append(ds, time.Since(t0))
	}
	return ds
}

func throughput() int64 {
	msg := make([]byte, *size)
	p := startPeer()
	defer p.stop()
	if *kind == "shm" {
		seq := (*uint32)(unsafe.Pointer(&p.m[0]))
		ack := (*uint32)(unsafe.Pointer(&p.m[4]))
		data := p.m[8:]
		for i := 1; i <= *n; i++ {
			copy(data, msg)
			atomic.StoreUint32(seq, uint32(i))
			for atomic.LoadUint32(ack) != uint32(i) {
			}
		}
		return int64(*size) * int64(*n)
	}
	for i := 0; i < *n; i++ {
		p.write(msg)
	}
	return int64(*size) * int64(*n)
}

// crashMode：对端立刻退出，本端仍等 ack；2 秒超时后按失败路径退出。
func crashMode() {
	path := shmPath()
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
	must(err)
	must(f.Truncate(int64(8 + *size)))
	must(f.Close())
	cmd := exec.Command(os.Args[0], "-child", "-kind", "shm", "-mode", "crash", "-addr", path, "-die")
	cmd.Stderr = os.Stderr
	must(cmd.Start())
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()
	m := openShm(path, *size)
	seq := (*uint32)(unsafe.Pointer(&m[0]))
	ack := (*uint32)(unsafe.Pointer(&m[4]))
	atomic.StoreUint32(seq, 1)
	done := make(chan uint32, 1)
	go func() {
		for {
			if v := atomic.LoadUint32(ack); v != 0 {
				done <- v
				return
			}
			time.Sleep(time.Millisecond)
		}
	}()
	select {
	case v := <-done:
		fmt.Printf("kind=shm mode=crash sent=1 ack=%d wait=ok exit=0\n", v)
	case <-time.After(2 * time.Second):
		fmt.Printf("kind=shm mode=crash sent=1 ack=0 wait=timeout exit=2\n")
		os.Exit(2)
	}
}

func childMain() {
	buf := make([]byte, *size)
	if *die {
		return
	}
	switch *kind {
	case "pipe":
		r, w := os.Stdin, os.Stdout
		if *mode == "lat" {
			for i := 0; i < *n; i++ {
				_, err := io.ReadFull(r, buf)
				if err != nil {
					return
				}
				_, _ = w.Write(buf)
			}
			return
		}
		_, _ = io.Copy(io.Discard, r)
	case "unix", "tcp":
		var c net.Conn
		var err error
		for i := 0; i < 100; i++ {
			if *kind == "unix" {
				c, err = net.Dial("unix", *addr)
			} else {
				c, err = net.Dial("tcp", *addr)
			}
			if err == nil {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		must(err)
		defer c.Close()
		if *mode == "lat" {
			for i := 0; i < *n; i++ {
				if _, err := io.ReadFull(c, buf); err != nil {
					return
				}
				_, _ = c.Write(buf)
			}
			return
		}
		_, _ = io.Copy(io.Discard, c)
	case "shm":
		f, err := os.OpenFile(*addr, os.O_RDWR, 0600)
		must(err)
		mm, err := syscall.Mmap(int(f.Fd()), 0, 8+*size, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
		must(err)
		seq := (*uint32)(unsafe.Pointer(&mm[0]))
		ack := (*uint32)(unsafe.Pointer(&mm[4]))
		data := mm[8:]
		var last uint32
		for {
			s := atomic.LoadUint32(seq)
			if s != last && s != 0 {
				last = s
				_ = data[0]
				atomic.StoreUint32(ack, s)
			}
		}
	}
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
