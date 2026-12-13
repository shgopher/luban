package service

// 应用层跨聚合编排是被允许的。
import (
	_ "shop/order/domain/inventory"
	_ "shop/order/domain/order"
)
