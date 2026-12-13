package main

import (
	"fmt"
	"math"
)

// 第 30 章概论的三笔账：只用四则运算与 math.Pow，不连网络、不读文件、不依赖第三方包。
// 输入都写在 main 里，换掉输入就能按自己的团队重算；输出没有计时与随机源。
func main() {
	fmt.Println("第 30 章三笔账（教学模型，输入见正文）")

	// 账一：一次变更要发几个服务。共库时表结构改动要让所有读写方一起发；数据独占时只发拥有这张表的服务。
	shared, owned := 5, 1
	fmt.Printf("账一 一次变更：共库 %d 个服务一起发；数据独占时只发 %d 个，少 %d 个发布协调\n", shared, owned, shared-owned)

	// 账二：关键路径上每跳都必须成功，可用性按 p^n 相乘；串行延迟按 s*t 相加。
	p, n, minutes := 0.999, 7, 43200.0 // p=每跳可用性，n=关键路径跳数，minutes=每月分钟数（30 天）
	avail := math.Pow(p, float64(n))
	oneAvail := p
	down := minutes * (1 - avail)
	oneDown := minutes * (1 - oneAvail)
	s, t := 7, 1 // s=串行跳数，t=每跳耗时（毫秒，同机房量级假设）
	fmt.Printf("账二 %d 跳关键路径：p=%.3f 时可用性 %.6f（单跳 %.6f），月停机 %.1f 分钟（单跳 %.1f 分钟）；串行延迟 %dms（s=%d，t=%dms）\n",
		n, p, avail, oneAvail, down, oneDown, s*t, s, t)

	// 账三：纯计算固定 50ms，每多一次跨网络请求—响应加 1ms（理想同机房量级假设，不是压测值）。
	pure, hop := 50, 1
	fmt.Printf("账三 纯计算 %dms、每跳 %dms：", pure, hop)
	for i, count := range []int{1, 2, 4, 100} {
		if i > 0 {
			fmt.Print("、")
		}
		fmt.Printf("%d 个子系统 %dms", count, pure+(count-1)*hop)
	}
	fmt.Println()
}
