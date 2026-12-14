package api

import orderapi "example.com/app/modules/order/api"

// Receipt 是支付回执。
type Receipt struct{ OK bool }

// Pay 演示逆向回调 order：与 order->payment 构成模块级循环。
func Pay(id int) Receipt { _ = orderapi.Name(); return Receipt{OK: true} }
