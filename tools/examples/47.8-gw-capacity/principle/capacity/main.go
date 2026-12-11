// 两段式容量：先按单核实测 QPS 算核数，再用连接数与单机上限否决「买一台大的」。
// 三个系数不是估的，来自同目录 ../prod/REPORT-prod.txt 的实测。
package main

import "fmt"

func main() {
	// 实测系数（Envoy 1.31.10，1 vCPU，HTTP/1.1 keep-alive，无 TLS，loopback）
	const (
		qpsAt40   = 4300  // CPU 43% 水位时的 QPS
		qpsMax    = 11000 // 1 vCPU 打满（106%）时的 QPS
		fdMax     = 65536 // 单机给 Envoy 的 fd 上限
		fdSelf    = 70    // Envoy 自己的监听、日志、admin 等占用的 fd
		targetQPS = 50000
		delayMS   = 300 // 假设平均请求耗时 300ms，用来估算常驻并发连接数
	)

	fmt.Printf("实测系数：1 vCPU / 43%% 水位 / %d QPS；打满 %d QPS；fd %d，自身占用 %d\n",
		qpsAt40, qpsMax, fdMax, fdSelf)
	fmt.Printf("目标：%d QPS\n\n", targetQPS)

	// 第一段：算理论核数
	cores40 := float64(targetQPS) / qpsAt40
	coresMax := float64(targetQPS) / qpsMax
	fmt.Println("第一段 算核数：")
	fmt.Printf("  按 40%% 水位：%d / %d = %.1f 核\n", targetQPS, qpsAt40, cores40)
	fmt.Printf("  按打满：      %d / %d = %.1f 核\n", targetQPS, qpsMax, coresMax)
	fmt.Printf("  → 取 %.0f 核：这是「算力够」的答案，和「能上线」不是一回事\n\n", cores40)

	// 第二段：连接数与故障冗余否决
	concurrent := targetQPS * delayMS / 1000
	perInstanceCap := fdMax - fdSelf
	fmt.Println("第二段 用连接数与单机上限否决：")
	fmt.Printf("  常驻并发连接 = %d QPS × %dms = %d 条\n", targetQPS, delayMS, concurrent)
	fmt.Printf("  单实例按 fd 算的连接上限 = %d - %d = %d 条（fd 1024 的实测是 952 条，扣掉自身后每个连接 1 个 fd）\n",
		fdMax, fdSelf, perInstanceCap)

	// 每台给 4 核：单台能扛 4 × qpsAt40
	perNode := 4 * qpsAt40
	nodes := (targetQPS + perNode - 1) / perNode
	fmt.Printf("  按每台 4 核（%d QPS）算，至少 %d 台\n", perNode, nodes)
	// N+1：挂一台，剩下的还要扛住目标
	for (nodes-1)*perNode < targetQPS {
		nodes++
	}
	fmt.Printf("  N+1：挂 1 台后剩 %d 台 × %d = %d QPS，仍 ≥ %d → 需要 %d 台 × 4 核 = %d 核\n",
		nodes-1, perNode, (nodes-1)*perNode, targetQPS, nodes, nodes*4)
	fmt.Printf("  每台连接数 = %d / %d ≈ %d 条，远低于 %d 的单机上限\n\n",
		concurrent, nodes, concurrent/nodes, perInstanceCap)

	// 长连接场景：约束换成连接数
	const wsConns = 100000
	fmt.Printf("换个场景：%d 条 WebSocket 长连接（QPS 很低）\n", wsConns)
	needByConn := (wsConns + perInstanceCap - 1) / perInstanceCap
	needTotal := needByConn
	for (needTotal-1)*perInstanceCap < wsConns {
		needTotal++
	}
	fmt.Printf("  按连接数算：至少 %d 台；N+1 后 %d 台\n", needByConn, needTotal)
	fmt.Println("  这时「每核 QPS」算得再准也没用：内存与 fd 先到顶")
}
