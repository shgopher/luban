// 原理版：两阶段提交 + 崩溃恢复。用两个文件当 redo / binlog，CRASH_AT 注入崩溃点。
// 输入固定：XID=40，把 c 从 0 改成 1；输出是恢复后的 c。
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func appendLine(path, line string) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	fmt.Fprintln(f, line)
}

func replay(redoPath, binPath string) {
	redo, _ := os.ReadFile(redoPath)
	bin, _ := os.ReadFile(binPath)
	switch {
	case strings.Contains(string(redo), "COMMIT"):
		fmt.Println("恢复动作：redo 有 COMMIT → 直接提交，c=1")
	case strings.Contains(string(bin), "Xid COMMIT"):
		appendLine(redoPath, "XID=40 COMMIT /* 恢复时补写 */")
		fmt.Println("恢复动作：redo 只有 PREPARE + binlog 完整(Xid) → 补提交，c=1")
	default:
		fmt.Println("恢复动作：redo 只有 PREPARE + binlog 不完整 → 回滚，c=0")
	}
}

func main() {
	dir, _ := os.MkdirTemp("", "luban4426-")
	redoPath := filepath.Join(dir, "redo.log")
	binPath := filepath.Join(dir, "binlog.log")
	os.WriteFile(redoPath, nil, 0644)
	os.WriteFile(binPath, nil, 0644)

	crash := os.Getenv("CRASH_AT")
	fmt.Printf("输入：XID=40，c: 0→1，崩溃点=%s\n", crash)
	appendLine(redoPath, "XID=40 PREPARE c:0->1")

	switch crash {
	case "A": // prepare 落盘，binlog 还没写
		replay(redoPath, binPath)
		return
	case "I": // binlog 写到一半，没有 Xid 提交事件
		appendLine(binPath, "XID=40 BEGIN")
		appendLine(binPath, "XID=40 UPDATE c:0->1")
		replay(redoPath, binPath)
		return
	}

	appendLine(binPath, "XID=40 BEGIN")
	appendLine(binPath, "XID=40 UPDATE c:0->1")
	appendLine(binPath, "XID=40 Xid COMMIT")

	if crash == "B" { // binlog 完整，redo 还是 prepare
		replay(redoPath, binPath)
		return
	}
	appendLine(redoPath, "XID=40 COMMIT")
	replay(redoPath, binPath)
}
