// 生产门禁：把 oasdiff breaking 的退出码变成 CI 可判的结果。
// 用法：go run . -base ../fixtures/base.yaml -revision ../fixtures/breaking.yaml
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
)

func main() {
	base := flag.String("base", "../fixtures/base.yaml", "已发布版本契约")
	revision := flag.String("revision", "../fixtures/breaking.yaml", "待发布版本契约")
	observe := flag.Bool("observe-only", false, "只报告不阻断（回滚/观察用）")
	flag.Parse()

	args := []string{"breaking", "--fail-on", "ERR", "--color", "never", *base, *revision}
	fmt.Printf("$ oasdiff %v\n", args)
	cmd := exec.Command("oasdiff", args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	rc := 0
	if err := cmd.Run(); err != nil {
		exit, ok := err.(*exec.ExitError)
		if !ok {
			fmt.Println("gate: oasdiff 不存在或无法执行")
			os.Exit(3)
		}
		rc = exit.ExitCode()
	}
	fmt.Printf("gate exit=%d\n", rc)
	switch rc {
	case 0:
		fmt.Println("gate: 未发现结构破坏性变更，允许合并（语义仍需人工评审）")
	case 1:
		if *observe {
			fmt.Println("gate: observe-only，破坏性变更只报告不阻断")
			rc = 0
		} else {
			fmt.Println("gate: 发现破坏性变更，阻断合并")
		}
	case 102:
		fmt.Println("gate: 契约文件解析失败，阻断合并")
	default:
		fmt.Println("gate: oasdiff 异常退出，阻断合并")
	}
	os.Exit(rc)
}
