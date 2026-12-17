package deadlock

import (
	"os"
	"testing"
	"time"
)

// TestDeadlock 默认跳过；只有环境变量 LUBAN539_DEADLOCK=1 时才真正触发死锁。
// 配合 -timeout=2s 运行，可以在 2 秒后看到完整 goroutine dump 并以非 0 退出。
func TestDeadlock(t *testing.T) {
	if os.Getenv("LUBAN539_DEADLOCK") != "1" {
		t.Skip("设置 LUBAN539_DEADLOCK=1 才会触发死锁")
	}
	// 给够时间让 -timeout 成为真正的超时来源，而不是测试自己 panic。
	time.Sleep(5 * time.Second)
	run()
}
