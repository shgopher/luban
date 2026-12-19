// 最小消息放大账本：普通订阅按消费者数复制，共享订阅组内轮转分一条。
package main

import "fmt"

type sub struct{ name, topic, group string } // group 非空表示共享订阅组

func main() {
	subs := []sub{{"规则引擎", "up/telemetry", ""}, {"告警", "up/telemetry", ""}, {"时序库", "up/telemetry", ""},
		{"网关-1", "dev/+/cmd", "gw"}, {"网关-2", "dev/+/cmd", "gw"}}
	recv, rr := map[string]int{}, map[string]int{}
	deliver := func(topic string) int {
		deliveries, used := 0, map[string]bool{}
		for _, s := range subs {
			if s.topic != topic || used[s.group] {
				continue
			}
			if s.group == "" { // 普通订阅：每个订阅者各收一份
				recv[s.name]++
				deliveries++
				continue
			}
			used[s.group] = true // 共享组：一条消息只投给组内一个成员
			members := []string{}
			for _, m := range subs {
				if m.group == s.group {
					members = append(members, m.name)
				}
			}
			recv[members[rr[s.group]%len(members)]]++
			rr[s.group]++
			deliveries++
		}
		return deliveries
	}
	n := deliver("up/telemetry")
	fmt.Printf("① 1 条遥测 × 3 个消费者 = %d 条投递\n", n)
	n = 0
	for i := 0; i < 8; i++ {
		n += deliver("dev/+/cmd")
	}
	fmt.Printf("② 8 条命令 × 共享组 gw = %d 条投递（网关-1 %d 条，网关-2 %d 条）\n", n, recv["网关-1"], recv["网关-2"])
	sent, budget := 0, 40
	for round := 1; sent < 100; round++ {
		step := min(budget, 100-sent) // 每拍最多投 budget 条，最后一拍只发剩下的
		sent += step
		fmt.Printf("③ 群控第 %d 拍：%d 条（累计 %d/100）\n", round, step, sent)
	}
}
