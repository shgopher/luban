package domain

import "example.com/shop/internal/util"

// Order 是业务核心里的订单类型。
type Order struct{ ID string }

// Label 故意调用 util：这是本夹具要检出的越界依赖。
func Label(o Order) string { return util.Format(o.ID) }
