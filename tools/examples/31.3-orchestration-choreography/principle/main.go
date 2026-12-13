// 31.3 原理版：把「编排 vs 协同」的账算成可复跑的整数。
// 计数口径见 README：消息数按投递次数计（一条事件投给 k 个订阅者 = k 条）。
package main

import "fmt"

var steps5 = []string{"order_placed", "stock_reserved", "payment_succeeded", "ship_prepared", "notify_sent"}

// orchestration: 1 条触发 + N 条命令 + N 条回复，每条恰好 1 个订阅者。
func orchestrationMessages(n int) int { return 1 + n + n }

// choreography: 第 i 步（从 0 数）的事件被它后面的 N-1-i 个步骤订阅，
// 外加 1 个审计订阅者；合计 N+(N-1)+...+1 = N(N+1)/2。
func choreographyMessages(n int) int { return n * (n + 1) / 2 }

func compensation(mode string) (executed, missed []string) {
	all := []string{"cancel_ship", "refund", "release_stock"}
	if mode == "编排" {
		return all, nil
	}
	// 协同：notify.failed 没有取消发货的订阅者；
	// 支付超时看门狗触发退款，退款事件触发释放库存。
	return []string{"refund", "release_stock"}, []string{"cancel_ship"}
}

func main() {
	fmt.Println("=== 一、消息量：按投递次数计 ===")
	fmt.Println("步数  编排(1+2N)  协同(N(N+1)/2)")
	for _, n := range []int{4, 5, 6, 7} {
		fmt.Printf("%d     %d           %d\n", n, orchestrationMessages(n), choreographyMessages(n))
	}
	fmt.Println()

	fmt.Println("=== 二、5 步协同的订阅关系（谁订阅谁的上游事件）===")
	total := 0
	for i, name := range steps5 {
		downstream := len(steps5) - 1 - i
		total += downstream + 1 // +1 是审计订阅者
		fmt.Printf("  %-18s <- 下游 %d 步 + 审计 1 = %d 个订阅者\n", name, downstream, downstream+1)
	}
	fmt.Printf("  合计投递 %d 条；编排同场景 %d 条\n", total, orchestrationMessages(len(steps5)))
	fmt.Println()

	fmt.Println("=== 三、4 步 Saga 失败后的补偿（notify 失败）===")
	for _, mode := range []string{"编排", "协同"} {
		done, miss := compensation(mode)
		fmt.Printf("%s：执行 %d/3 条 -> %v", mode, len(done), done)
		if len(miss) > 0 {
			fmt.Printf("；漏掉 -> %v（notify.failed 没有订阅者）", miss)
		}
		fmt.Println()
	}
}
