package order

// 聚合根的行为留在包内，不反向依赖基础设施。
type Order struct {
	ID    string
	Total int
}

func (o *Order) ApplyDiscount() {
	if o.Total >= 100 {
		o.Total -= 10
	}
}
