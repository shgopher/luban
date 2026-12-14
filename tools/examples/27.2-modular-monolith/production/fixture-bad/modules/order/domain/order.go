package domain

import (
	"example.com/app/modules/payment/api"
	"example.com/app/modules/user/internal/secret"
)

// CreateOrder 演示两处违规：直接读 user 内部实现，又回头被 payment 依赖成环。
func CreateOrder(h secret.PasswordHash) api.Receipt { return api.Pay(1) }
