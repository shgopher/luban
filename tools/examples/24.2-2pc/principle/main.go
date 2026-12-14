// 24.2 原理版：两阶段提交的状态机与三个故障场景，不依赖任何外部组件。
// 跑法：GOFLAGS=-p=1 go run main.go
package main

import "fmt"

type participant struct {
	name      string
	state     string // idle / prepared / committed / aborted
	canCommit bool   // 投票：账户余额够不够
	msgs      *int
}

func (p *participant) send(s string) {
	*p.msgs++
	fmt.Println("  ", s)
}

// 阶段一：执行到本地可提交状态，落盘（这里用状态赋值代表），回 yes/no
func (p *participant) prepare() bool {
	p.send(fmt.Sprintf("%s <- prepare", p.name))
	vote := "no"
	if p.canCommit {
		p.state = "prepared"
		vote = "yes"
	} else {
		p.state = "aborted"
	}
	p.send(fmt.Sprintf("%s -> %s", p.name, vote))
	return p.canCommit
}

// 阶段二：按协调者决定提交或回滚
func (p *participant) decide(commit bool) {
	p.send(fmt.Sprintf("%s <- decide", p.name))
	if commit {
		p.state = "committed"
		p.send(fmt.Sprintf("%s -> ack (committed)", p.name))
	} else {
		p.state = "aborted"
		p.send(fmt.Sprintf("%s -> ack (aborted)", p.name))
	}
}

func states(a, b *participant) string {
	return fmt.Sprintf("%s=%s, %s=%s", a.name, a.state, b.name, b.state)
}

// 场景一：全票通过，协调者写 commit 决定后广播
func sceneCommit() {
	msgs := 0
	a := &participant{name: "订单库", canCommit: true, msgs: &msgs}
	b := &participant{name: "账户库", canCommit: true, msgs: &msgs}
	fmt.Println("【场景一】无故障：全票 yes → commit")
	yes := a.prepare() && b.prepare()
	fmt.Printf("  投票结果：%v\n", yes)
	if yes {
		a.decide(true)
		b.decide(true)
	}
	fmt.Printf("  最终状态：%s ｜ 消息数：%d\n\n", states(a, b), msgs)
}

// 场景二：协调者收齐投票后崩溃，决定没发出
func sceneCoordinatorCrash() {
	msgs := 0
	a := &participant{name: "订单库", canCommit: true, msgs: &msgs}
	b := &participant{name: "账户库", canCommit: true, msgs: &msgs}
	fmt.Println("【场景二】协调者收齐 yes 后崩溃：决定没发出")
	a.prepare()
	b.prepare()
	fmt.Printf("  协调者崩溃；最终状态：%s ｜ 消息数：%d\n", states(a, b), msgs)
	fmt.Println("  参与者停在 prepared：既不敢自己提交，也不敢自己回滚，只能等\n")
}

// 场景三：一个参与者回 no，协调者全局 abort
func sceneVoteNo() {
	msgs := 0
	a := &participant{name: "订单库", canCommit: true, msgs: &msgs}
	b := &participant{name: "账户库", canCommit: false, msgs: &msgs}
	fmt.Println("【场景三】账户库投 no（余额不足）→ 全局 abort")
	yes := a.prepare() && b.prepare()
	fmt.Printf("  投票结果：%v\n", yes)
	a.decide(yes)
	b.decide(yes)
	fmt.Printf("  最终状态：%s ｜ 消息数：%d\n\n", states(a, b), msgs)
}

func main() {
	fmt.Println("两阶段提交：participant 状态 idle → prepared → committed/aborted")
	fmt.Println("（prepared 表示已落盘、持锁、等最终决定）\n")
	sceneCommit()
	sceneCoordinatorCrash()
	sceneVoteNo()
	fmt.Println("断言：三个场景都没有出现「一个 committed、另一个 aborted」——2PC 保住原子性，")
	fmt.Println("代价是场景二全员卡在 prepared（阻塞窗口）。")
}
