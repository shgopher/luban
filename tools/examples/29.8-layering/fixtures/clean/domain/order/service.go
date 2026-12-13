package order

// 领域服务只在本聚合包内；要跨聚合时去应用层编排。
func NewOrder(id string, total int) *Order {
	return &Order{ID: id, Total: total}
}
