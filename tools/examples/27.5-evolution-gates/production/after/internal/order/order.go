package order

import (
	"example.com/luban275/after/internal/payment/api"
	userapi "example.com/luban275/after/internal/user/api"
)

// Create 只依赖对方公开的 API；实现换成远程调用也不需要改这里。
func Create(name string) string {
	return api.Fee(userapi.Level(name))
}
