// Package leak 用 goleak 抓 goroutine 泄漏：testdata 里故意留一条不退出的 goroutine。
package leak

import "time"

// StartWorker 起一条永久运行的 goroutine，用于演示泄漏检测。
// 真实代码里这种"后台任务"如果没有关闭通道，测试结束后就留在进程里。
func StartWorker() {
	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			// 永不做退出判断 —— 泄漏。
		}
	}()
}
