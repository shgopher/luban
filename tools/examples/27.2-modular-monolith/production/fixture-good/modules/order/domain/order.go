package domain

import (
	orderapi "example.com/app/modules/order/api"
	userapi "example.com/app/modules/user/api"
)

// CreateOrder 修复后：只走 user 的公开 API，不再碰 internal。
func CreateOrder() string { return orderapi.Name() + userapi.VerifyLabel() }
