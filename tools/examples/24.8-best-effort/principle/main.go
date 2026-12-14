// 最大努力通知·原理版：用 map 和切片把「通知 → 退避重试 → 幂等 → 查询兜底」跑一遍。
// 不连任何外部组件。完整注解见 tools/examples/24.8-best-effort/README.md。
package main

import "fmt"

// notify 模拟一次 HTTP POST。对端用一张幂等表去重，键是 bizID+event。
// 返回 (httpCode, 新入账条数)：对端处理成功返回 200，只有第一次入账，重复返回 0。
func notify(peer map[string]bool, bizID, event string) (int, int) {
	key := bizID + "|" + event
	if peer[key] {
		return 200, 0 // 幂等命中：成功返回，但不重复入账
	}
	peer[key] = true
	return 200, 1
}

// deliver 按退避序列投递，直到某次成功；全失败则转「待对账」。
// plan 是这次每一步的对端返回码：200 成功，500 对端暂时故障。
func deliver(peer map[string]bool, bizID, event string, backoff []int, plan []int) (attempts int, state string, credited int) {
	for i, code := range plan {
		attempts = i + 1
		if i < len(backoff) {
			fmt.Printf("  第%d次投递（退避 %ds）：HTTP %d\n", attempts, backoff[min(i, len(backoff)-1)], code)
		} else {
			fmt.Printf("  第%d次投递：HTTP %d\n", attempts, code)
		}
		if code == 200 {
			_, n := notify(peer, bizID, event)
			credited = n
			state = "NOTIFIED"
			return
		}
	}
	state = "PENDING_RECONCILE" // 超过重试上限，交给对账
	return
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func main() {
	backoff := []int{1, 5, 30} // 秒；原理版不真的睡，只打印退避序列

	// 场景1：一次就成功。
	peer := map[string]bool{}
	fmt.Println("场景1 一次送达")
	a, s, c := deliver(peer, "pay-1001", "PAID", backoff, []int{200})
	fmt.Printf("  → 投递 %d 次，状态 %s，本次入账 %d 条\n\n", a, s, c)

	// 场景2：前两次 500，第三次成功。
	peer = map[string]bool{}
	fmt.Println("场景2 两次故障后成功")
	a, s, c = deliver(peer, "pay-1002", "PAID", backoff, []int{500, 500, 200})
	fmt.Printf("  → 投递 %d 次，状态 %s，本次入账 %d 条\n\n", a, s, c)

	// 场景3：重试超限 → 待对账；对端其实没收到，靠主动查询补回来。
	peer = map[string]bool{}
	fmt.Println("场景3 重试超限，对端主动查询兜底")
	a, s, c = deliver(peer, "pay-1003", "PAID", backoff, []int{500, 500, 500, 500})
	fmt.Printf("  → 投递 %d 次，状态 %s，本次入账 %d 条\n", a, s, c)
	// 对端拿 bizID 来查我方状态接口，拿到结果后自己补单；补的时候再走一次通知，幂等保证只入账一次。
	fmt.Println("  对端带 bizId=pay-1003 调用查询接口 → 得到 {status:PAID, sign:...}")
	_, n := notify(peer, "pay-1003", "PAID")
	fmt.Printf("  对端按查询结果补单 → 入账 %d 条，最终幂等表大小 %d\n\n", n, len(peer))

	// 场景4：同一业务通知两次（重试与补偿叠加），对端只入账一次。
	peer = map[string]bool{}
	fmt.Println("场景4 重复通知，对端幂等去重")
	_, n1 := notify(peer, "pay-1004", "PAID")
	_, n2 := notify(peer, "pay-1004", "PAID")
	fmt.Printf("  第一次入账 %d 条，第二次入账 %d 条，累计 %d 条\n", n1, n2, n1+n2)
}
