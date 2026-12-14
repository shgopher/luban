package main

import (
	"errors"
	"fmt"
	"sync"
)

type account struct {
	available int64
	frozen    int64
}

type branch struct {
	user   string
	amount int64
	status string
}

// participant 只保留 TCC 状态机：业务表和分支表用两个 map 表示。
// 真正上生产时，这两个 map 换成同一库里的两张表，状态规则不变。
type participant struct {
	mu       sync.Mutex
	accounts map[string]*account
	branches map[string]*branch
}

func newParticipant() *participant {
	return &participant{
		accounts: map[string]*account{"alice": {available: 1000}},
		branches: make(map[string]*branch),
	}
}

func (p *participant) key(txID, branchID string) string { return txID + "/" + branchID }

// Try：先看有没有 CANCELLED 栅栏，再冻结余额。
func (p *participant) Try(txID, branchID, user string, amount int64) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	k := p.key(txID, branchID)
	if b, ok := p.branches[k]; ok {
		if b.status == "CANCELLED" {
			fmt.Println("   ↳ Try 发现 CANCELLED 记录，空执行（挡住悬挂）")
			return nil
		}
		fmt.Println("   ↳ Try 重复到达，幂等返回")
		return nil
	}
	acc := p.accounts[user]
	if acc == nil || acc.available < amount {
		return errors.New("可用余额不足")
	}
	acc.available -= amount
	acc.frozen += amount
	p.branches[k] = &branch{user: user, amount: amount, status: "TRIED"}
	return nil
}

// Confirm：只有 TRIED 能推进到 CONFIRMED，重复调用不再扣冻结。
func (p *participant) Confirm(txID, branchID string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	k := p.key(txID, branchID)
	b, ok := p.branches[k]
	if !ok {
		p.branches[k] = &branch{status: "CONFIRMED"}
		return errors.New("空提交：没有 Try 记录，需人工介入")
	}
	switch b.status {
	case "CONFIRMED":
		fmt.Println("   ↳ Confirm 重复到达，幂等返回")
		return nil
	case "CANCELLED":
		return errors.New("已回滚的分支不能再 Confirm")
	}
	p.accounts[b.user].frozen -= b.amount
	b.status = "CONFIRMED"
	return nil
}

// Cancel：查无记录时写 CANCELLED，既是空回滚也是防悬挂的栅栏。
func (p *participant) Cancel(txID, branchID, user string, amount int64) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	k := p.key(txID, branchID)
	b, ok := p.branches[k]
	if !ok {
		p.branches[k] = &branch{user: user, amount: amount, status: "CANCELLED"}
		fmt.Println("   ↳ Cancel 查无 Try 记录：写入 CANCELLED（空回滚 + 防悬挂）")
		return nil
	}
	switch b.status {
	case "CANCELLED":
		fmt.Println("   ↳ Cancel 重复到达，幂等返回")
		return nil
	case "CONFIRMED":
		return errors.New("已确认的分支不能回滚，只能冲正")
	}
	acc := p.accounts[b.user]
	acc.frozen -= b.amount
	acc.available += b.amount
	b.status = "CANCELLED"
	return nil
}

func (p *participant) show(tag string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	a := p.accounts["alice"]
	fmt.Printf("[%s] alice 可用=%d 冻结=%d\n", tag, a.available, a.frozen)
}

func main() {
	p := newParticipant()

	fmt.Println("① 正常：Try → Confirm")
	_ = p.Try("tx1", "b1", "alice", 100)
	_ = p.Confirm("tx1", "b1")
	p.show("tx1")

	fmt.Println("② 空回滚：Try 从未执行，Cancel 到达")
	_ = p.Cancel("tx2", "b1", "alice", 100)
	p.show("tx2")

	fmt.Println("③ 悬挂：Cancel 先到，Try 迟到")
	_ = p.Cancel("tx3", "b1", "alice", 100)
	_ = p.Try("tx3", "b1", "alice", 100)
	p.show("tx3")

	fmt.Println("④ 幂等：Confirm / Cancel 各重复一次")
	_ = p.Try("tx4", "b1", "alice", 200)
	_ = p.Confirm("tx4", "b1")
	_ = p.Confirm("tx4", "b1")
	_ = p.Try("tx5", "b1", "alice", 300)
	_ = p.Cancel("tx5", "b1", "alice", 300)
	_ = p.Cancel("tx5", "b1", "alice", 300)
	p.show("tx4+tx5")

	fmt.Println("⑤ 空提交：Confirm 先于 Try 到达")
	fmt.Println("   错误：", p.Confirm("tx6", "b1"))
	p.show("tx6")
}
