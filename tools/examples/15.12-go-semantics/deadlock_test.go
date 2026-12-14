package main

import (
	"os"
	"testing"
)

// TestStringerDeadlockCaughtByTimeout 让不可重入锁的死锁可被 go test -timeout 抓成失败。
// 默认跳过；只有 RUN_DEADLOCK_DEMO=1 go test -run Deadlock -timeout 1s 才执行。
func TestStringerDeadlockCaughtByTimeout(t *testing.T) {
	if os.Getenv("RUN_DEADLOCK_DEMO") != "1" {
		t.Skip("set RUN_DEADLOCK_DEMO=1 to run the deadlock demo")
	}
	c := &Customer{id: "c-1"}
	if err := c.UpdateAge(-1); err != nil {
		t.Fatalf("不应走到这里：%v", err)
	}
}
