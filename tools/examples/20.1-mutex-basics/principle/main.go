// 20.1 原理版：三笔账，不依赖任何中间件，go run . 即可复现。
// 账 1 时间戳并列如何击穿安全性；账 2 字典序决胜如何修复；账 3 fencing token 如何拒绝旧持有者。
package main

import (
	"fmt"
	"math/rand"
)

const rounds = 1000
const nodes = 3

// 账 1 + 账 2：固定种子，1000 轮、3 节点、20ms 窗口，时间戳粒度 10ms。
func tieAccounts() (ties, violA, enterB, violB int) {
	rnd := rand.New(rand.NewSource(3))
	for r := 0; r < rounds; r++ {
		ts := make([]int, nodes)
		for i := range ts {
			t := rnd.Float64() * 20
			ts[i] = int(t / 10) // 时间戳粒度 10ms，取值只有 0 和 1
		}
		min := ts[0]
		for _, v := range ts {
			if v < min {
				min = v
			}
		}
		cnt := 0
		for _, v := range ts {
			if v == min {
				cnt++
			}
		}
		if cnt > 1 {
			ties++
		}

		// 规则 A：只比时间戳，最小者都进入 —— 并列时多人同时进入。
		enteredA := 0
		for i := range ts {
			ok := true
			for j := range ts {
				if j != i && ts[j] < ts[i] {
					ok = false
				}
			}
			if ok {
				enteredA++
			}
		}
		if enteredA > 1 {
			violA++
		}

		// 规则 B：先比时间戳，再比节点 id，全序只有一个最小者。
		enteredB := 0
		for i := range ts {
			winner := true
			for j := range ts {
				if j == i {
					continue
				}
				if ts[j] < ts[i] || (ts[j] == ts[i] && j < i) {
					winner = false
				}
			}
			if winner {
				enteredB++
			}
		}
		enterB += enteredB
		if enteredB != 1 {
			violB++
		}
	}
	return
}

// 账 3：fencing token —— 存储层只接受 token 严格大于已见最大值的写。
type write struct {
	name  string
	token int
}

func fencing(seen int, writes []write) {
	for _, w := range writes {
		verdict := "接受"
		if w.token <= seen {
			verdict = "拒绝"
		} else {
			seen = w.token
		}
		fmt.Printf("  %-12s token=%d 已见最大=%d → %s（当前最大=%d）\n",
			w.name, w.token, seen, verdict, seen)
	}
}

func main() {
	ties, violA, enterB, violB := tieAccounts()
	fmt.Printf("账1 规则A（只比时间戳）：%d 轮里 %d 轮并列（%.1f%%），安全性被破坏 %d 轮\n",
		rounds, ties, 100*float64(ties)/rounds, violA)
	fmt.Printf("账2 规则B（时间戳+id 全序）：%d 轮共进入 %d 人次，破坏 %d 轮（每轮恰好 1 人）\n",
		rounds, enterB, violB)
	fmt.Println("账3 fencing token：存储层已见最大 token=1，收到三笔写")
	fencing(1, []write{
		{"旧持有者A", 1}, // 令牌不增长：拒绝
		{"新持有者B", 2}, // 令牌增长：接受
		{"旧持有者A恢复", 1}, // 令牌回退：拒绝
	})
}
