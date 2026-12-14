package main

import (
	"errors"
	"fmt"
)

const (
	statusNew  = 0 // 待发送
	statusSent = 1 // 已发送
	statusDead = 2 // 死信
	maxRetry   = 3 // 重试上限
)

type message struct {
	id, topic, payload string
	status, retries    int
}

// store 是「本地库」：账户表 + outbox 表 + 消费端幂等表。
type store struct {
	accounts map[string]int64
	outbox   []*message
	applied  map[string]bool
}

func newStore() *store {
	return &store{
		accounts: map[string]int64{"alice": 1000, "bob": 0},
		applied:  map[string]bool{},
	}
}

// transfer 把扣款、入账、写消息放进同一个本地事务：要么全成，要么全不成。
func (s *store) transfer(from, to string, amount int64, id string) error {
	if s.accounts[from] < amount {
		return errors.New("余额不足")
	}
	s.accounts[from] -= amount
	s.accounts[to] += amount
	s.outbox = append(s.outbox, &message{
		id: id, topic: "account.transferred",
		payload: fmt.Sprintf("%s→%s %d元", from, to, amount), status: statusNew,
	})
	return nil
}

// relay 扫 status=NEW 的消息投递；pub 注入投递动作，用来模拟 MQ 超时。
func (s *store) relay(pub func(*message) error) {
	for _, m := range s.outbox {
		if m.status != statusNew {
			continue
		}
		if err := pub(m); err != nil {
			m.retries++
			if m.retries >= maxRetry {
				m.status = statusDead
				fmt.Printf("  ☠ %s 重试%d次仍失败 → DEAD + 告警\n", m.id, m.retries)
			} else {
				fmt.Printf("  ✗ %s 投递失败（第%d次）：%v\n", m.id, m.retries, err)
			}
			continue
		}
		m.status = statusSent
		fmt.Printf("  ✓ %s 投递成功（status %d→%d）\n", m.id, statusNew, statusSent)
	}
}

// consume 按 msg_id 去重；同一条消息到达两次，下游只处理一次。
func (s *store) consume(m *message) {
	if s.applied[m.id] {
		fmt.Printf("  ↺ 消费 %s：重复，丢弃\n", m.id)
		return
	}
	s.applied[m.id] = true
	fmt.Printf("  → 消费 %s：%s（发积分）\n", m.id, m.payload)
}

func (s *store) show(tag string) {
	fmt.Printf("  [%s] alice=%d bob=%d\n", tag, s.accounts["alice"], s.accounts["bob"])
	for _, m := range s.outbox {
		fmt.Printf("  [%s] 消息 %s status=%d retries=%d\n", tag, m.id, m.status, m.retries)
	}
}

func main() {
	fmt.Println("== 场景1：投递失败2次后成功，同一消息消费两次 ==")
	s := newStore()
	_ = s.transfer("alice", "bob", 100, "m-1")
	s.show("事务提交后")
	failLeft := 2
	pub := func(m *message) error {
		if failLeft > 0 {
			failLeft--
			return errors.New("MQ 超时")
		}
		return nil
	}
	for i := 1; i <= 4; i++ {
		fmt.Printf("  第%d轮relay：\n", i)
		s.relay(pub)
	}
	s.consume(s.outbox[0])
	s.consume(s.outbox[0])
	s.show("最终")

	fmt.Println("\n== 场景2：三次都失败 → 转死信 ==")
	s2 := newStore()
	_ = s2.transfer("alice", "bob", 100, "m-2")
	alwaysFail := func(*message) error { return errors.New("MQ 不可达") }
	for i := 1; i <= 3; i++ {
		fmt.Printf("  第%d轮relay：\n", i)
		s2.relay(alwaysFail)
	}
	s2.show("最终")

	fmt.Println("\n== 场景3：余额不足 → 整笔回滚，不写消息 ==")
	s3 := newStore()
	err := s3.transfer("alice", "bob", 2000, "m-3")
	fmt.Printf("  transfer 返回：%v\n", err)
	s3.show("回滚后")
}
