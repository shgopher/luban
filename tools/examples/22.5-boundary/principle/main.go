// 22.5 原理版：四条理论边界各开一张「成本账单」。
// 输入是常量（故障数 f、节点数、心跳间隔）；输出全部可手算，不依赖网络或时间。
package main

import "fmt"

func main() {
	fmt.Println("== 边界一：拜占庭要 3f+1，崩溃只要 2f+1 ==")
	for f := 1; f <= 3; f++ {
		cft, bft := 2*f+1, 3*f+1
		fmt.Printf("f=%d  CFT 最少 %d 副本，写需 %d 票；BFT 最少 %d 副本，写需 %d 票；多付 %d 副本\n",
			f, cft, f+1, bft, 2*f+1, bft-cft)
	}

	fmt.Println("== 边界二：CAP——3 副本被切成 2|1 ==")
	// CP：少数派拒绝写；AP：两边都接受写，恢复后要合并。
	cpWrite, cpReject := 1, 1 // 多数派 2 票可写；少数派 1 票 < 2，拒绝
	apSides, apTotal, apConflict := 2, 2, 1 // 两侧各写一笔，共 2 笔，冲突 1 处
	fmt.Printf("CP: 多数派写成功=%d，少数派拒绝=%d（一致性优先，少数派不可用）\n", cpWrite, cpReject)
	fmt.Printf("AP: 两侧各写 1 笔，共 %d 笔（%d 侧）；恢复后需合并 %d 处冲突（可用性优先）\n", apTotal, apSides, apConflict)

	fmt.Println("== 边界三：FLP——超时把「永远等不到」换成「等到就换主」 ==")
	heartbeat, fastTimeout, slowTimeout := 50, 150, 300 // 毫秒
	fmt.Printf("心跳 %dms：超时 %dms≈%d 次心跳，超时 %dms≈%d 次心跳；\n",
		heartbeat, fastTimeout, fastTimeout/heartbeat, slowTimeout, slowTimeout/heartbeat)
	fmt.Println("  取短：切主快但易误判；取长：不误判但故障恢复慢——这笔延迟必须付。")

	fmt.Println("== 边界四：两将军——确认的确认没有终点 ==")
	for round := 1; round <= 3; round++ {
		fmt.Printf("第 %d 次确认：A 仍不知道 B 是否知道 A 收到了 B 的确认（需第 %d 次）\n", round, round+1)
	}
	fmt.Println("工程止损：不再追求「确认到底」，改用幂等键+重试+对账。")
}
