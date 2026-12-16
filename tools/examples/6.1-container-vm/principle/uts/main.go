// 原理版：namespace 隔离的是「视野」，不是「进程」。
// 给当前进程新建一个 UTS namespace（只管 hostname），在里面改名；
// 同一个进程看到的 hostname 变了，宿主上的一个字节都没动。
// 需要 Linux + CAP_SYS_ADMIN：docker run --rm --cap-add SYS_ADMIN golang:1.24-alpine go run main.go
package main

import (
	"fmt"
	"os/exec"
	"strings"
	"syscall"
)

func hostName() string {
	out, err := exec.Command("hostname").Output()
	if err != nil {
		return "<no hostname command>"
	}
	return strings.TrimSpace(string(out))
}

func main() {
	before := hostName()
	fmt.Println("第 1 步 · 新 namespace 之前，本进程看到的 hostname:", before)

	// 只隔离 hostname 这一项，不碰文件系统、PID、网络。
	if err := syscall.Unshare(syscall.CLONE_NEWUTS); err != nil {
		panic(err) // 没有 CAP_SYS_ADMIN 时会在这里失败
	}
	if err := syscall.Sethostname([]byte("container-x")); err != nil {
		panic(err)
	}

	// 进程还是那个进程，只是它看到的 hostname 换了。
	fmt.Println("第 2 步 · 新 namespace 之后，同一进程看到的 hostname:", hostName())
	fmt.Println("第 3 步 · 新名字只在新 namespace 内有效，外层 hostname 由外层 shell 复核")
}
