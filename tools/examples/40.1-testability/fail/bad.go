package bad

import "time"

type Result struct {
	PaidAt time.Time
}

// Pay 直接调用 time.Now()：时钟是隐式依赖，测试无法指定它。
func Pay() Result {
	return Result{PaidAt: time.Now()}
}
