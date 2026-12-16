package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func main() {
	cluster := os.Getenv("LUBAN716_CLUSTER")
	if cluster == "" {
		cluster = "d78-control-plane"
	}
	out, err := exec.Command("docker", "exec", cluster, "kubectl", "get", "minerset", "ms-1", "-n", "luban716").CombinedOutput()
	if err == nil {
		fmt.Println("cleaner: K8s 对象还在，跳过清理")
		return
	}
	if !strings.Contains(string(out), "NotFound") {
		fmt.Printf("cleaner: 意外错误 %s\n", strings.TrimSpace(string(out)))
		return
	}
	path := "/root/luban716-verify-20261215/db-residue.txt"
	before, _ := os.ReadFile(path)
	fmt.Printf("cleaner before: %q\n", strings.TrimSpace(string(before)))
	if err := os.WriteFile(path, []byte(""), 0o644); err != nil {
		fmt.Println("cleaner: 写回失败", err)
		return
	}
	after, _ := os.ReadFile(path)
	fmt.Printf("cleaner after: %q\n", strings.TrimSpace(string(after)))
}
