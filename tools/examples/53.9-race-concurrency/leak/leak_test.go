package leak

import (
	"testing"

	"go.uber.org/goleak"
)

// TestMain 在每个包的所有测试跑完后检查残留 goroutine。
// 一旦有测试启动了不退出的 goroutine，goleak.VerifyTestMain 会让进程以非 0 退出并打印栈。
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

// TestWorkerLeaks 故意启动一条不退出 goroutine：goleak 会在测试结束时报泄漏。
func TestWorkerLeaks(t *testing.T) {
	StartWorker()
}
