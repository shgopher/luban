// 验证 Linux 单条环境变量上限：构造 200 KiB 的值后 exec 一个子进程。
package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func main() {
	big := strings.Repeat("A", 200*1024)
	cmd := exec.Command("/bin/true")
	cmd.Env = append(os.Environ(), "BIG="+big)
	_, err := cmd.CombinedOutput()
	fmt.Printf("value_bytes=%d exec_err=%v\n", len(big), err)
	if err != nil {
		os.Exit(1)
	}
}
