// 第 17 章概论的五笔账：只用 Go 标准库，固定输入，不联网、不取时间、不用随机数。
package main

import "fmt"

func main() {
	// 账 1：网线断开，A/B 两侧各来一笔写。CP 只接多数派；AP 两侧都接，合并时只留一个值。
	fmt.Println("[1] 分区取舍：两侧各 1 笔写；CP 接受 1/2，AP 接受 2/2 但合并后只留 1 个值")

	// 账 2：同一个系统里三个操作分别下注，一个按 CP、两个按 AP。
	cpOps, apOps := 1, 2
	fmt.Printf("[2] 三选二：3 个操作 = %d 个 CP + %d 个 AP；贴「AP」漏 %d 个，贴「CP」漏 %d 个\n", cpOps, apOps, cpOps, apOps)

	// 账 3：PACELC 的 Else 分支。本地写 2ms，跨副本往返 12ms；100 万笔每笔多等一次往返。
	localMs, rttMs, writes := 2, 12, 1_000_000
	extraMs := int64(rttMs) * int64(writes)
	fmt.Printf("[3] 延迟账：一致写 %dms，低延迟写 %dms；%d 笔多付 %dms ≈ %.2f 小时\n",
		localMs+rttMs, localMs, writes, extraMs, float64(extraMs)/3_600_000)

	// 账 4：BASE 的 100 笔订单，3 笔卡在中间态；对账补回 2、取消 1，重复投递被幂等吸收。
	total, suspended, recovered, cancelled, duplicate := 100, 3, 2, 1, 0
	fmt.Printf("[4] BASE：%d 笔订单有 %d 笔中间态；对账补回 %d、取消 %d，重复投递新增 %d 笔，最终不一致 %d 笔\n",
		total, suspended, recovered, cancelled, duplicate, suspended-recovered-cancelled+duplicate)

	// 账 5：可交换的单调求和能各自算；去重计数不能把两地的计数直接相加。
	fmt.Println("[5] 协调边界：求和 2+3=5，并集求和也是 5，可不协调；去重计数 2+2=4，并集只有 3 个，必须协调")
}
