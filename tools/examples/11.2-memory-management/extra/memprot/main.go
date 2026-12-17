package main

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

func minflt() int {
	b, _ := os.ReadFile("/proc/self/stat")
	s := string(b)
	i := strings.LastIndex(s, ")")
	f := strings.Fields(s[i+1:])
	n, _ := strconv.Atoi(f[7]) // state 起第 8 个字段 = 开头的 minflt
	return n
}

func main() {
	if os.Getenv("SEGV") == "1" {
		p, _ := syscall.Mmap(-1, 0, 4096, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_PRIVATE|syscall.MAP_ANONYMOUS)
		p[0] = 1
		syscall.Mprotect(p, syscall.PROT_READ)
		p[0] = 2 // 向只读页写：触发保护错误
		return
	}
	f, _ := os.CreateTemp("", "cow-*")
	f.WriteString("ORIGINAL")
	f.Close()
	fd, _ := syscall.Open(f.Name(), syscall.O_RDWR, 0)
	p, _ := syscall.Mmap(fd, 0, 4096, syscall.PROT_READ, syscall.MAP_PRIVATE)
	fmt.Printf("mapped_before=%c\n", p[0])
	syscall.Mprotect(p, syscall.PROT_READ|syscall.PROT_WRITE)
	before := minflt()
	p[0] = 'X' // 私有映射写时复制：只改本进程这一页，不改文件
	after := minflt()
	fmt.Printf("minflt_before=%d minflt_after=%d delta=%d\n", before, after, after-before)
	fmt.Printf("mapped_after=%c\n", p[0])
	b, _ := os.ReadFile(f.Name())
	fmt.Printf("file_byte=%c\n", b[0])
	syscall.Munmap(p)
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), "SEGV=1")
	out, err := cmd.CombinedOutput()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	fmt.Printf("segv_exit=%d\n", code)
	if len(lines) > 0 {
		fmt.Printf("segv_first=%s\n", lines[0])
	}
}
