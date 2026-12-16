// 原理版：namespace 只换「视野」，不换进程本身。
// 给当前进程新建一个 UTS namespace（只管 hostname），在里面改名；
// 同一个进程看到的 hostname 变了，外层 shell 看到的主机名一个字节都没动。
// 需要 Linux + CAP_SYS_ADMIN：远程 Ubuntu 直接用 root 跑。
package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

func hostname() string {
	out, err := exec.Command("hostname").Output()
	if err != nil {
		return "<no hostname command>"
	}
	return strings.TrimSpace(string(out))
}

func link(p string) string {
	target, err := os.Readlink(p)
	if err != nil {
		return "<unreadable>"
	}
	return target
}

func main() {
	fmt.Println("before_hostname =", hostname())
	fmt.Println("before_ns_uts =", link("/proc/self/ns/uts"))
	if err := syscall.Unshare(syscall.CLONE_NEWUTS); err != nil {
		panic(err) // 没有 CAP_SYS_ADMIN 时会在这里失败
	}
	if err := syscall.Sethostname([]byte("luban63")); err != nil {
		panic(err)
	}
	fmt.Println("after_hostname =", hostname())
	fmt.Println("after_ns_uts =", link("/proc/self/ns/uts"))
	fmt.Println("外层 hostname 由外层 shell 复核")
}
