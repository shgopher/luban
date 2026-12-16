package main

import "fmt"

// 算例参数：换成本机房的数字即可复算；不是任何云厂商的报价。
func main() {
	const (
		serverPrice = 80000.0       // 元/台
		months      = 36.0          // 3 年折旧
		vcpu        = 128.0         // 每台 vCPU 数
		watt        = 550.0         // 满配功耗（瓦）
		kwhPrice    = 0.7           // 元/kWh
		rack        = 80.0          // 元/月，机柜摊销
		network     = 800.0         // 元/月，网络
		ops         = 30000.0 / 200 // 元/月/台，1 人管 200 台
		cloudUnit   = 220.0         // 元/vCPU·月，公有云按量算例单价
	)
	power := watt / 1000 * kwhPrice * 730
	monthly := serverPrice/months + power + rack + network + ops
	full := monthly / vcpu
	fmt.Printf("固定成本=%.2f元/月 功耗=%.2f元/月 满负荷=%.2f元/vCPU·月\n", monthly, power, full)
	for _, u := range []float64{0.05, 0.10, 0.20, 0.40, 0.70, 0.90} {
		effective := full / u
		choice := "自建"
		if effective > cloudUnit {
			choice = "公有云"
		}
		fmt.Printf("利用率%3.0f%% 有效成本=%7.2f 元/vCPU·月 选%s\n", u*100, effective, choice)
	}
	fmt.Printf("盈亏平衡利用率=%.2f%%\n", full/cloudUnit*100)
}
