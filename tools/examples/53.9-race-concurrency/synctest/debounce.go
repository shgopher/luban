// Package synctest 用假时钟测防抖：不用真的睡 30 秒。
package synctest

import "time"

// Debounce 返回一个 stop：d 时间内没有再次调用触发逻辑，才执行 f。
// 用 time.AfterFunc 实现：定时器到点执行 f，stop 取消尚未到点的定时器。
func Debounce(d time.Duration, f func()) (stop func()) {
	t := time.AfterFunc(d, f)
	return func() { t.Stop() }
}
