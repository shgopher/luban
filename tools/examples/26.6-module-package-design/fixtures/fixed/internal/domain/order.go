package domain

// Order 是业务核心里的订单类型。
type Order struct{ ID string }

// Label 只在核心内部拼接，不再依赖 util。
func Label(o Order) string { return "order:" + o.ID }
