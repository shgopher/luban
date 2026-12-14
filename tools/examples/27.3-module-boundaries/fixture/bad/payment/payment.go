package payment

import "example.com/app27/order"

// Ready 回调订单模块：两个模块在代码层形成环。
func Ready() bool { return order.Check("1") }
