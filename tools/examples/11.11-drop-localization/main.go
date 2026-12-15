package main

import "fmt"

// 一次压测里 10 个包的观察值：键是包序号，值是它停下的位置。
// 数字固定，不读 /proc、不依赖网卡，两端 go run 输出逐字相同。
var stopped = map[int]string{
	2:  "link",      // ① 链路层：errors / overruns
	4:  "ring",      // ② 驱动 ring 已满
	6:  "netfilter", // ④ iptables DROP
	7:  "accept",    // ⑤ accept 队列溢出
	9:  "netfilter", // ④ 第二条 DROP 规则
	10: "recvq",     // ⑥ 应用还没 read（留在 Recv-Q，不是丢）
}

func main() {
	total := 10
	cnt := map[string]int{"link": 0, "ring": 0, "netfilter": 0, "accept": 0, "recvq": 0, "read": 0}
	seen := 0
	for i := 1; i <= total; i++ {
		where, stoppedHere := stopped[i]
		if where == "link" || where == "ring" {
			// 还没进协议栈，摄像头看不到
			cnt[where]++
			continue
		}
		// 过了 ring 才到 tcpdump 的摄像头（L2 软中断、netfilter 之前）
		seen++
		if stoppedHere {
			cnt[where]++
			continue
		}
		cnt["read"]++
	}
	fmt.Printf("入网卡 %d\n", total)
	fmt.Printf("tcpdump 可见 %d\n", seen)
	fmt.Printf("① 链路丢 %d ② ring 丢 %d\n", cnt["link"], cnt["ring"])
	fmt.Printf("④ netfilter 丢 %d ⑤ accept 队列丢 %d ⑥ 应用未读 %d\n", cnt["netfilter"], cnt["accept"], cnt["recvq"])
	fmt.Printf("应用读到 %d\n", cnt["read"])
	fmt.Printf("对账 %d = %d+%d+%d+%d+%d+%d\n", total, cnt["link"], cnt["ring"], cnt["netfilter"], cnt["accept"], cnt["recvq"], cnt["read"])
	fmt.Printf("可见 %d = %d+%d+%d+%d\n", seen, cnt["netfilter"], cnt["accept"], cnt["recvq"], cnt["read"])
}
