package order

import (
	"example.com/luban275/before/internal/payment"
	userinternal "example.com/luban275/before/internal/user/internal"
)

// Create 直接拿用户模块的内部结构，边界被击穿。
func Create(name string) string {
	return payment.Fee(userinternal.Level(name)) + "-" + payment.Prefix()
}
