package main

import "fmt"

// 只算固定与弹性的盈亏平衡小时数，公式与 ../main.go 第二节一致。
func main() {
	const fixed, monthHours, mul, days = 800.0, 730.0, 1.6, 30.0
	hour := fixed / monthHours * mul
	h := fixed / (hour * days)
	fmt.Printf("弹性时价：%.4f 元/节点·小时（两位小数显示 %.2f）\n", hour, hour)
	fmt.Printf("盈亏平衡：%.1f 小时/天\n", h)
	fmt.Printf("每天 8 小时：弹性 %.0f 元/月，固定 %.0f 元/月\n", 8*hour*days, fixed)
}
