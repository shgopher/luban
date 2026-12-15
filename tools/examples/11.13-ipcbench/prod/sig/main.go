package main

// 标准信号合并演示：父进程先 SIGSTOP 子进程，再连发 3 个 SIGUSR1，最后 SIGCONT。
// 子进程只处理自己收到的信号；只操作本程序启动的 PID。

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"
)

var delivered atomic.Int32

func main() {
	if len(os.Args) > 1 && os.Args[1] == "-child" {
		childMain()
		return
	}
	cmd := exec.Command(os.Args[0], "-child")
	stdout, err := cmd.StdoutPipe()
	must(err)
	cmd.Stderr = os.Stderr
	must(cmd.Start())
	line, err := bufio.NewReader(stdout).ReadString('\n')
	must(err)
	fmt.Print(line)
	pid := cmd.Process.Pid
	must(syscall.Kill(pid, syscall.SIGSTOP))
	for i := 0; i < 3; i++ {
		must(syscall.Kill(pid, syscall.SIGUSR1))
	}
	must(syscall.Kill(pid, syscall.SIGCONT))
	time.Sleep(300 * time.Millisecond)
	must(syscall.Kill(pid, syscall.SIGTERM))
	rest, _ := io.ReadAll(stdout)
	fmt.Print(string(rest))
	_ = cmd.Wait()
}

func childMain() {
	ch := make(chan os.Signal, 16)
	signal.Notify(ch, syscall.SIGUSR1, syscall.SIGTERM)
	fmt.Println("signal child=ready")
	for s := range ch {
		if s == syscall.SIGUSR1 {
			delivered.Add(1)
			continue
		}
		fmt.Printf("signal sent=3 delivered=%d\n", delivered.Load())
		return
	}
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
