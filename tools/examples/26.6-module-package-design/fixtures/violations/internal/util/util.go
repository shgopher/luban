package util

import "example.com/shop/internal/infra/config"

// Format 给订单号加前缀。
func Format(s string) string { return config.Prefix + s }
