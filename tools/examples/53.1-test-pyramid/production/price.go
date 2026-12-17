package pyramid

// Total 计算订单金额：单价乘以数量，满 3 件打 9 折。
// 纯函数，不碰任何外部依赖——这是它能进单元测试层的前提。
func Total(unit, qty int) int {
	if qty <= 0 || unit <= 0 {
		return 0
	}
	sum := unit * qty
	if qty >= 3 {
		sum = sum * 9 / 10
	}
	return sum
}
