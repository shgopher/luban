package main

import (
	"fmt"
	"math"
)

// 第四篇 L2 架构风格的三把尺子：切、连、放。
// 只用四则运算与 math.Pow，不连网络、不读文件、不用计时和随机源。
// 输入都写在 main 里，换掉就能按自己的系统重算；输出在任何机器、任何 Go 版本都一样。
func main() {
	fmt.Println("第四篇 L2 架构风格 · 三笔账（教学模型，输入见正文）")

	// 账一 · 切：一次业务规则变更，要回归几个部件。
	// 按技术角色切（controller/service/dao 三层、后端共用一个 service）：规则散在共用层，
	// 所有业务能力都得跟着回归；按变化原因切（每个能力独占一块）：只回归拥有它的那块 + 组装入口。
	abilities := 8      // 系统里的业务能力数
	byRole := abilities // 按技术角色切：改动落在共用层，8 个能力全回归
	byChange := 2       // 按变化原因切：拥有该能力的那块 + 一个组装入口
	fmt.Printf("账一 一次规则变更要回归的部件数：按技术角色切 %d 个，按变化原因切 %d 个，少 %d 个\n",
		byRole, byChange, byRole-byChange)

	// 账二 · 连：切开之后一次协作的代价。
	// 进程内 1ns、网络一跳 50µs 都是量级假设，不是压测值；50µs 与 30.1 实测的本机 HTTP p50 约 63µs、远程约 47µs 同量级。
	// 看的是数量级，不是精确值。
	inProcNs, netNs := 1.0, 5e4 // 50µs = 50_000 ns
	fmt.Printf("账二 一次协作：进程内 %.0f ns，网络 %.0f ns，差 %.0f 倍\n",
		inProcNs, netNs, netNs/inProcNs)
	// 关键路径每跳都必须成功，可用性按 p^n 相乘。
	p, n, minutes := 0.999, 3, 43200.0 // p=单跳可用性，n=关键路径跳数，minutes=每月分钟数（30 天）
	avail := math.Pow(p, float64(n))
	fmt.Printf("     关键路径 %d 跳：可用性 %.6f（单跳 %.6f），每月停机 %.1f 分钟（单跳 %.1f 分钟）\n",
		n, avail, p, minutes*(1-avail), minutes*(1-p))

	// 账三 · 放：摆在哪的代价。光纤里光速约 200000 km/s，往返 RTT = 2*距离/速度。
	// 距离取约 10km（同可用区）、100km（同城跨区）、2000km（跨区域）；一次请求串 5 次往返。
	speed, rtts := 200000.0, 5 // km/s，一个个请求里串行的往返次数
	for _, d := range []float64{10, 100, 2000} {
		rtt := 2 * d / speed * 1000 // 单次往返的毫秒数
		fmt.Printf("账三 单程 %.0f km：往返 %.2f ms，串 %d 次往返 %.1f ms\n",
			d, rtt, rtts, rtt*float64(rtts))
	}
	// 失败域：均摊到 N 个实例，挂掉一个影响的流量上界（假设没有自动摘流）。
	for _, instances := range []int{1, 10} {
		fmt.Printf("     失败域：%d 个实例时挂 1 个影响 %.0f%% 流量\n",
			instances, 100.0/float64(instances))
	}
}
