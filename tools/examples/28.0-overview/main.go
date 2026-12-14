package main

import "fmt"

// compatible 判断某次变更下，这个客户端版本与这个服务端版本能否正常配合。
// 这是教学模型的约定，不是任何真实框架的兼容性规则。
func compatible(client, server, change string) bool {
	_ = server // 本模型的失败只取决于客户端版本，服务端两版都存在
	if change == "删必填字段" && client == "v1" {
		return false // 老客户端按旧字段读，字段没了就读不到
	}
	return true // 新增可选字段：老客户端忽略，新客户端读得到
}

func main() {
	fmt.Println("第 28 章四笔账（教学模型，输入见正文）")

	// 账一：契约。两个客户端版本、两个服务端版本，两两组合。
	clients := []string{"v1", "v2"}
	servers := []string{"v1", "v2"}
	combos, removeBad, addBad := 0, 0, 0
	for _, c := range clients {
		for _, s := range servers {
			combos++
			if !compatible(c, s, "删必填字段") {
				removeBad++
			}
			if !compatible(c, s, "加可选字段") {
				addBad++
			}
		}
	}
	fmt.Printf("账一 契约版本：%d×%d=%d 组合；删必填字段坏 %d/%d；加可选字段坏 %d/%d\n",
		len(clients), len(servers), combos, removeBad, combos, addBad, combos)

	// 账二：粗粒度。rtt 是跨城一次往返的假设值，不是实测。
	rtt := 30
	fine, coarse := 7*rtt, 1*rtt
	fmt.Printf("账二 粒度：7×%dms=%dms；1×%dms=%dms；省 %dms\n", rtt, fine, rtt, coarse, fine-coarse)

	// 账三：连线。点对点两两一条；总线每个系统一进一出两条。
	for _, n := range []int{4, 5, 10} {
		fmt.Printf("账三 连线：%d 系统点对点 %d×%d÷2=%d 条；总线 2×%d=%d 条\n",
			n, n, n-1, n*(n-1)/2, n, 2*n)
	}
	fmt.Println("账三 交叉点：N=5 时两种接法都是 10 条，N>5 总线才开始省线")

	// 账四：Saga 逆序补偿。失败点之前成功的步骤，都要反向补一次。
	steps := []string{"预占库存", "扣款", "发货"}
	for failedAt := 1; failedAt <= len(steps); failedAt++ {
		done := failedAt - 1
		need := done
		actual := need
		if done >= 1 {
			actual-- // 假设「预占库存」这一步的补偿订阅漏了
		}
		fmt.Printf("账四 补偿：第 %d 步「%s」失败 → 已完成 %d 步、需逆序补偿 %d 次；漏订一个 → 实际 %d 次",
			failedAt, steps[failedAt-1], done, need, actual)
		if actual < need {
			fmt.Printf("、%d 个状态悬挂", need-actual)
		}
		fmt.Println()
	}
}
