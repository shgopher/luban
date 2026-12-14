package payment

import "example.com/luban275/before/internal/order"

// Fee 又回头调用 order，两个模块互为前提，形成环。
func Fee(level string) string {
	if level == "order" {
		return order.Prefix() + level
	}
	return "fee:" + level
}

func Prefix() string { return "pre:" }
