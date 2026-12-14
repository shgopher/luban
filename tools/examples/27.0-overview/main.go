package main

import "fmt"

// team 是一组会改同一个进程的人。releases 是每周发布次数，people 是每次要签字的人数。
type team struct {
	name     string
	releases int
	people   int
}

func main() {
	fmt.Println("第 27 章三笔账（教学模型，输入见正文）")

	// 账一：协作面 = 每周发布次数 × 每次涉及的人数。
	// 假设 order 每周发 2 次、每次 2 人；payment 1 次 1 人；notice 3 次 2 人。
	teams := []team{{"order", 2, 2}, {"payment", 1, 1}, {"notice", 3, 2}}
	total, mainLoad := 0, 0
	for _, t := range teams {
		touch := t.releases * t.people
		total += touch
		if t.name != "notice" {
			mainLoad += touch // 不拆时三组人共用一条发布通道
		}
	}
	splitLoad := total - mainLoad // 拆出 notice 后，它走独立通道
	fmt.Printf("账一 协作面：单进程 %d 人·次/周共用 1 条发布通道\n", total)
	fmt.Printf("账一 拆出 notice：主进程 %d，独立通道 %d，最忙通道从 %d 降到 %d\n",
		mainLoad, splitLoad, total, max(mainLoad, splitLoad))

	// 账二：环里任一节点变更，环上所有节点都要跟着验证；链上只验证改动的那个。
	ring := []string{"order", "payment", "notice"}
	chain := []string{"order", "payment", "notice"}
	fmt.Printf("账二 环：%d 个模块互相牵连，改 1 处要连带验证 %d 个\n", len(ring), len(ring))
	fmt.Printf("账二 链：改上游 %s 且接口不变，只需验证 1 个；下游 %v 不受牵连\n",
		chain[0], chain[1:])

	// 账三：拆进程后每多一个进程，就多一份制品、部署和日志流。
	procs := 2
	fmt.Printf("账三 单进程：1 制品 / 1 部署 / 1 日志流\n")
	extra := 3 * (procs - 1) // 三个类别各多一份
	fmt.Printf("账三 拆 %d 进程：%d 制品 / %d 部署 / %d 日志流，多 %d 样要管\n",
		procs, procs, procs, procs, extra)
	crossings := 3 // 假设一次业务动作要跨 3 次进程边界
	fmt.Printf("账三 一次业务动作跨 %d 次进程边界：%d 次序列化 + %d 个新失败面\n",
		crossings, crossings, crossings)
}
