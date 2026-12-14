package main

// 原理版：把 FLP 的“临界执行”缩到两台机器、一条在途消息。
// 无网络、无随机：用同一份本地视图派生两条执行，展示确定性规则的两难。

import "fmt"

type state struct {
	proposal int   // 自己的提议
	inbox    []int // 已送达的消息；空 = 什么回复都没等到
}

// 确定性规则只看本地视图：有收到别人的值就取它，否则取自己的提议。
// 同一视图必给同一结果，这正是 FLP 里“确定性”的含义。
func decide(s state) int {
	if len(s.inbox) > 0 {
		return s.inbox[0]
	}
	return s.proposal
}

func main() {
	a := state{proposal: 0, inbox: []int{}} // A 提议 0
	b := state{proposal: 1, inbox: []int{}} // B 提议 1

	// 临界执行 S：B 的投票 1 在途，A 的收件箱仍是空的。
	fmt.Println("S = {A 提议 0，B 提议 1，B→A 消息 1 在途，A.inbox=[]}")
	fmt.Printf("A 本地视图 → proposal=%d inbox=%v\n", a.proposal, a.inbox)

	// 扩展一：B 崩溃（消息永远不到）。唯一正常的 A 必须终止。
	dA1 := decide(a)
	fmt.Printf("扩展一 B 崩溃：A 决定 %d，B 不决定\n", dA1)

	// 扩展二：B 只是慢，消息送达后按同一规则决定。
	withMsg := a
	withMsg.inbox = []int{1}
	dA2, dB2 := decide(withMsg), decide(b)
	fmt.Printf("扩展二 B 未崩溃：A 收到 1 后决定 %d，B 决定 %d\n", dA2, dB2)

	// 把“一步之差”重复三次：对手每次都只延迟那条关键消息。
	fmt.Println("\n对手把消息再延迟三轮（视图不变 → 仍可走到 0-valent 或 1-valent）：")
	for round := 1; round <= 3; round++ {
		fmt.Printf("  第 %d 轮 A.inbox=%v → 崩溃扩展=%d，送达扩展=%d，仍是二价\n",
			round, a.inbox, decide(a), decide(withMsg))
	}

	ok1 := dA1 == 0 && dA2 == 1 && dB2 == 1
	fmt.Printf("\n事实：A 在两条执行里的本地视图逐字相同；确定规则给出的决定分别是 %d 与 %d\n", dA1, dA2)
	if ok1 {
		fmt.Println("结论：要终止就得在视图相同处决定；要一致就不能决定。异步 + 崩溃 + 确定性 → 无法两全。")
	}
}
