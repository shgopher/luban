// 第 31 章 事件驱动 · 概论：三笔账的最小复现。
// 只用四则运算，不连 Redis、不依赖第三方包，go run . 即可跑。
// 三笔账的输入取自本章各节已复跑的示例（31.1 / 31.3 / 31.5），换一组输入结论会变。
package main

import "fmt"

func main() {
	fmt.Println("第 31 章三笔账（教学模型，输入见正文）")

	// 账一：加下游的账。命令点对点，N 个下游发 N 条；事件广播，发布 1 条、N 个消费组各收一份。
	// 取自 31.1：命令单消费者组，事件两消费组各收同一条；31.2：新增 audit 组从历史起点开始，生产者不改。
	downstreams := 4
	commandSends := downstreams
	eventPublishes := 1
	eventDeliveries := downstreams
	fmt.Printf("账一 通知 %d 个下游：命令发 %d 条并等 %d 个回执；事件发布 %d 条、投递 %d 份，上游一行不改\n",
		downstreams, commandSends, commandSends, eventPublishes, eventDeliveries)

	// 账二：投递量的账。N 步流程，编排 1+2N 条（线性），协同 N(N+1)/2 条（平方）。
	// 取自 31.3 principle-raw.txt：5 步编排 11 条、协同 15 条。
	steps := 5
	orchestration := 1 + 2*steps
	choreography := steps * (steps + 1) / 2
	fmt.Printf("账二 %d 步流程：编排投递 %d 条（1+2N），协同投递 %d 条（N(N+1)/2），差 %d 条\n",
		steps, orchestration, choreography, choreography-orchestration)

	// 账三：可靠投递的账。20000 条事件、ack 丢 5%、消费前崩 2% 的模拟结果取自 31.5 principle-output.txt。
	// at-most 生效 19557（丢 443）；at-least 无幂等处理 20963（多 963 次重投）；加幂等生效回到 20000。
	total, lostAtMost, dupNoIdem := 20000, 443, 963
	atMostEffective := total - lostAtMost
	atLeastHandled := total + dupNoIdem
	fmt.Printf("账三 %d 条事件：at-most 生效 %d（丢 %d）；at-least 处理 %d（多 %d 次重投）；加幂等生效回到 %d、重复与丢失均为 0\n",
		total, atMostEffective, lostAtMost, atLeastHandled, dupNoIdem, total)
}
