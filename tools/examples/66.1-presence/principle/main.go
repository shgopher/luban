// 66.1 在线状态 presence 与输入中：原理版（纯标准库，不依赖 Redis）
//
// 规则：
//  1. presence 按设备记心跳过期时间，用户聚合状态 = 任意一台设备未过期即 online；
//  2. 同一用户多设备、状态没变化时不重复广播（去重）；
//  3. “输入中”是短命信号：节流 3 秒内最多广播一次，5 秒没续期自动消失。
package main

import (
	"fmt"
	"sort"
)

const ttl = 30

type dev struct{ lastHB int }

func aggregate(devs map[string]*dev, now int) (int, string) {
	n := 0
	for _, d := range devs {
		if d != nil && d.lastHB+ttl > now {
			n++
		}
	}
	if n > 0 {
		return n, "online"
	}
	return 0, "offline"
}

func main() {
	devs := map[string]*dev{"phone": {0}, "pad": {0}, "desktop": nil}
	n, st := aggregate(devs, 0)
	fmt.Printf("t=0   phone 上线、pad 上线、desktop 离线 → 在线设备 %d，聚合状态 %s\n", n, st)

	devs["phone"].lastHB = 20 // 只续了手机，pad 不续
	fmt.Printf("t=20  phone 心跳续期（pad 不续）\n")

	n, st = aggregate(devs, 35) // pad 0+30<35 过期；phone 20+30>35 还在
	lastPhone := devs["phone"].lastHB
	fmt.Printf("t=35  pad 过期（上次心跳 t=0，TTL %d）→ 在线设备 %d，聚合状态 %s\n", ttl, n, st)

	n, st = aggregate(devs, 55) // phone 20+30=50<55 过期
	fmt.Printf("t=55  phone 过期（上次心跳 t=%d）→ 在线设备 %d，聚合状态 %s，last_seen=t%d\n",
		lastPhone, n, st, lastPhone)

	// 输入中：5 次按键事件，节流 3 秒
	events := []int{20, 21, 23, 25, 27}
	lastSend := -100
	sent, suppressed := 0, 0
	out := []int{}
	for _, t := range events {
		if t-lastSend < 3 {
			suppressed++
			continue
		}
		lastSend = t
		sent++
		out = append(out, t)
	}
	sort.Ints(out)
	fmt.Printf("输入中：%d 次输入事件 %v，节流 3s → 广播 %d 次 %v，抑制 %d 次\n",
		len(events), events, sent, out, suppressed)
	fmt.Printf("输入中 TTL 5s：最后一次广播 t=27 → t=31 仍显示、t=32 自动清除\n")

	fmt.Printf("群聊成本：500 人群、150 人在线、3 次广播 → %d 次推送（不节流 5 次 → %d 次）\n",
		150*sent, 150*len(events))
}
