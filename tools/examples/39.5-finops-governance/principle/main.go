package main

import "fmt"

// line 是账单里的一行：一个服务、上月用量、本月用量、上月单价、本月单价。
// 它对应数据库里账单明细表的一行——就像你用 GORM db.Find(&lines) 捞出来的结构体，
// 但读云厂商导出的账单不必写 SQL，用 Go 读进来就能算。
type line struct {
	service  string
	q0, q1   float64 // 上月、本月用量
	p0, p1   float64 // 上月、本月单价
}

func main() {
	rows := []line{
		{"对象存储", 60000, 78000, 0.15, 0.15}, // 单位 GB·月
		{"数据库", 20000, 20000, 1.00, 1.05},   // 单位 实例·h
	}
	for _, r := range rows {
		volume := (r.q1 - r.q0) * r.p0          // 量效应：多用的部分按旧价算
		price := r.q0 * (r.p1 - r.p0)           // 价效应：旧用量按涨价算
		cross := (r.q1 - r.q0) * (r.p1 - r.p0) // 交叉项：又多用又涨价
		fmt.Printf("%s 量 %+.0f  价 %+.0f  交叉 %+.0f  Δ %+.0f\n",
			r.service, volume, price, cross, volume+price+cross)
	}
}
