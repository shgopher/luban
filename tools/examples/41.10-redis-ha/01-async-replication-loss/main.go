// 异步复制的丢数窗口：最小模拟（对应 41.10「一次写入要过几道闸」一节）。
//
// 模型只有一条规则：主库收到写立刻返回 OK（异步复制不等待从库），
// 每条写要在 120ms 后才落到从库；主库在 1.2s 时永久宕机。
// 于是「已确认但还没到从库」的那一小段写入，全部丢失。
//
// 同步模式的吞吐也在这里对拍：每条写必须等从库落地（120ms）才确认，
// 同样的写间隔 50ms，吞吐直接掉下来——这就是「拧紧第二道闸的代价」。
//
// 跑法：go run .
package main

import (
	"fmt"
	"time"
)

const (
	writeEvery = 50 * time.Millisecond   // 客户端每 50ms 发一条写
	replLag    = 120 * time.Millisecond  // 异步复制延迟：从库比主库晚 120ms 收到
	deathAt    = 1200 * time.Millisecond // 主库在此刻永久宕机
)

func main() {
	// 异步模式：主库立刻确认；写落到从库还要再走 replLag
	asyncAcked, asyncLost := 0, 0
	for t := time.Duration(0); t < deathAt; t += writeEvery {
		asyncAcked++
		if t+replLag >= deathAt { // 从库收到时主库已经没了：这条写永远到不了
			asyncLost++
		}
	}

	// 同步模式：主库必须等 replLag 才能确认下一条，吞吐被拖慢
	syncAcked := 0
	for t := time.Duration(0); t < deathAt; t += writeEvery + replLag {
		syncAcked++
	}

	asyncRate := int(time.Second / writeEvery)
	syncRate := int(time.Second / (writeEvery + replLag))
	fmt.Printf("异步复制：已确认 %d 条，丢失 %d 条（丢的是最后 %.0fms 内的写入）\n",
		asyncAcked, asyncLost, float64(replLag)/float64(time.Millisecond))
	fmt.Printf("同步复制：同样时长只确认 %d 条（吞吐约 %d 条/秒 vs 异步 %d 条/秒）\n",
		syncAcked, syncRate, asyncRate)
	fmt.Println("结论：异步复制省下的延迟，正是宕机瞬间「已确认但未复制」的丢数窗口。")
}
