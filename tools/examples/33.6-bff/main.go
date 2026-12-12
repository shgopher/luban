package main

import "fmt"

const (
	services   = 6     // 商品/库存/价格/评价/推荐/用户
	clients    = 4     // Web / iOS / Android / 小程序
	objKB      = 8.0   // 每个服务返回的对象大小（KB）
	mobileTrim = 0.30  // 移动端真正需要的字段占比
	rttMs      = 200.0 // 移动网络 RTT
)

func main() {
	fmt.Println("=== 直连 N 个服务 vs 一个 BFF（移动端视角）===")
	fmt.Printf("%-34s %-14s %-14s %s\n", "指标", "直连", "BFF", "变化")

	// ① 首屏请求数
	fmt.Printf("%-34s %-14d %-14d %s\n", "首屏请求数", services, 1,
		fmt.Sprintf("-%.0f%%", (1-1.0/float64(services))*100))

	// ② 下行字节
	directKB := float64(services) * objKB
	bffKB := directKB * mobileTrim
	fmt.Printf("%-34s %-14s %-14s %s\n", "下行字节/次（移动端）",
		fmt.Sprintf("%.1f KB", directKB), fmt.Sprintf("%.1f KB", bffKB),
		fmt.Sprintf("-%.0f%%", (1-mobileTrim)*100))

	// ③ 串行首屏延迟（客户端一个个调）
	fmt.Printf("%-34s %-14s %-14s %s\n", "串行首屏延迟（RTT 200ms）",
		fmt.Sprintf("%.0f ms", float64(services)*rttMs), fmt.Sprintf("%.0f ms", rttMs+30),
		fmt.Sprintf("-%.0f%%", (1-(rttMs+30)/(float64(services)*rttMs))*100))

	// ④ 客户端侧集成点
	fmt.Printf("%-34s %-14d %-14d %s\n", "客户端侧集成点", clients*services, clients,
		fmt.Sprintf("-%.0f%%", (1-float64(clients)/float64(clients*services))*100))

	// ⑤ 服务改字段时要发版的端数
	fmt.Printf("%-34s %-14d %-14d %s\n", "服务改字段要发版的端数", clients, 0, "-100%")

	fmt.Printf("\nBFF 侧要维护的适配点 = %d 个 BFF × %d 个服务 = %d 个（集中在服务端，可复用、可灰度）\n",
		clients, services, clients*services)
	fmt.Printf("直连时这些适配逻辑分散在 %d 个客户端里，且要跟随客户端发版（iOS 审核 1–3 天）\n", clients)
}
