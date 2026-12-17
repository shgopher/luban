package main

import (
	"fmt"
	"os"
	"strings"
	"syscall"
)

func main() {
	fmt.Printf("before: uid=%d euid=%d\n", os.Getuid(), os.Geteuid())
	fmt.Println("setgroups:", syscall.Setgroups([]int{}))
	fmt.Println("setgid:", syscall.Setgid(65534))
	fmt.Println("setuid:", syscall.Setuid(65534))
	fmt.Printf("after: uid=%d euid=%d\n", os.Getuid(), os.Geteuid())
	_, err := os.Open("/etc/shadow")
	fmt.Printf("open_shadow_err=%v\n", err)
	b, _ := os.ReadFile("/proc/self/status")
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "Uid:") || strings.HasPrefix(line, "CapEff:") {
			fmt.Println(line)
		}
	}
}
