package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

// ---------- ② 进程隔离 ----------

// 同一进程：10 个 goroutine 共享一个地址空间。
// 0 号 panic 且没人 recover，Go 运行时直接终止整个进程，另外 9 个也跟着死。
func childGroup() {
	fmt.Println("group: 10 个 goroutine 上线")
	done := make(chan struct{}, 10)
	for i := 0; i < 10; i++ {
		go func(i int) {
			if i == 0 {
				time.Sleep(100 * time.Millisecond)
				panic("worker-0: 下游返回 nil")
			}
			time.Sleep(400 * time.Millisecond)
			done <- struct{}{}
		}(i)
	}
	for i := 0; i < 10; i++ {
		<-done
	}
	fmt.Println("group: 10 个 worker 完成")
}

// 独立进程里的一个 worker：0 号崩溃，其余 9 个正常干完。
func childWorker(id int) {
	fmt.Printf("worker-%d 上线\n", id)
	if id == 0 {
		time.Sleep(100 * time.Millisecond)
		panic("worker-0: 下游返回 nil")
	}
	time.Sleep(400 * time.Millisecond)
	fmt.Printf("worker-%d 完成\n", id)
}

func spawn(args ...string) (string, int) {
	exe, err := os.Executable()
	if err != nil {
		return "", -1
	}
	cmd := exec.Command(exe, args...)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = io.Discard // panic 栈打到 stderr，这里只关心进程还在不在
	if err := cmd.Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return out.String(), ee.ExitCode()
		}
		return out.String(), -1
	}
	return out.String(), 0
}

func runPanic() {
	groupOut, groupCode := spawn("-demo=child-group")
	groupDone := strings.Count(groupOut, "worker 完成")

	procDone, crashed := 0, 0
	for i := 0; i < 10; i++ {
		out, code := spawn("-demo=child-worker", fmt.Sprintf("-id=%d", i))
		if code != 0 {
			crashed++
			continue
		}
		if strings.Contains(out, "完成") {
			procDone++
		}
	}

	fmt.Println("① 同一进程：10 个 goroutine 共用一个地址空间")
	fmt.Printf("   child-group 退出码 %d，完成 %d/10 个 worker——panic 之后整个进程没了\n\n", groupCode, groupDone)
	fmt.Println("② 10 个独立进程：每个 worker 一个进程（共享内核，不共享地址空间）")
	fmt.Printf("   崩溃 %d 个（worker-0，退出码 2）；完成 %d/10 个 worker，其余继续服务\n", crashed, procDone)
}
