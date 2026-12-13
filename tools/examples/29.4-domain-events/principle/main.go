// 29.4 原理版：不连 MySQL、不连 MQ，纯标准库走一遍「同库落库 → relay 投递 → 幂等消费」。
// 固定时钟与 ID；注入一次投递失败，展示 outbox 保留与重投去重。不删除任何对象。
package main

import "fmt"

type Event struct {
	ID, Type, AggregateID, TraceID string
	Version                        int
	OccurredAt, Payload            string
	Sent                           bool
}

type Order struct {
	id, status string
	version    int
	events     []Event
}

func (o *Order) Place(sku string, qty int) {
	o.version++
	o.status = "placed"
	o.events = append(o.events, Event{
		ID: fmt.Sprintf("evt-%03d", o.version), Type: "OrderPlaced",
		AggregateID: o.id, TraceID: "4bf92f", Version: o.version,
		OccurredAt: "2026-10-29T20:43:57+08:00",
		Payload:    fmt.Sprintf("sku=%s,qty=%d", sku, qty),
	})
}

type Store struct {
	order  *Order
	outbox []Event
}

// Commit 代表一个数据库事务：订单状态和 outbox 同时生效。
func (s *Store) Commit() int {
	s.outbox = append(s.outbox, s.order.events...)
	s.order.events = nil
	return len(s.outbox)
}

// Relay 只投递未发送的事件；投递失败就保留，等下一轮重试。
func (s *Store) Relay(pub func(Event) bool) (sent, pending int) {
	for i := range s.outbox {
		if s.outbox[i].Sent {
			continue
		}
		if pub(s.outbox[i]) {
			s.outbox[i].Sent = true
			sent++
		} else {
			pending++
		}
	}
	return
}

type Consumer struct {
	seen    map[string]bool
	handled int
}

func (c *Consumer) Handle(e Event) {
	if c.seen[e.ID] {
		fmt.Printf("  跳过重复 %s（幂等）\n", e.ID)
		return
	}
	c.seen[e.ID] = true
	c.handled++
	fmt.Printf("  处理 %s v%d payload=%s trace=%s\n", e.Type, e.Version, e.Payload, e.TraceID)
}

func main() {
	o := &Order{id: "ord-1001", status: "created"}
	o.Place("sku-9", 2)
	st := &Store{order: o}
	e := o.events[0]
	fmt.Printf("[1] 下单产生事件：%s v%d @%s\n", e.Type, e.Version, e.OccurredAt)
	fmt.Printf("[2] Commit：订单状态=%s，outbox 落库 %d 条\n", o.status, st.Commit())

	c := &Consumer{seen: map[string]bool{}}
	fail := true
	sent, pending := st.Relay(func(ev Event) bool {
		if fail {
			fmt.Printf("[3] 投递 %s 失败：connection refused\n", ev.ID)
			return false
		}
		fmt.Printf("[5] 重投 %s 成功\n", ev.ID)
		return true
	})
	fmt.Printf("[4] 首次投递：成功 %d / 待重投 %d，订单状态仍是 %s\n", sent, pending, o.status)
	fail = false
	sent, pending = st.Relay(func(ev Event) bool {
		fmt.Printf("[5] 重投 %s 成功\n", ev.ID)
		return true
	})
	fmt.Printf("[6] 重试后：成功 %d / 待重投 %d\n", sent, pending)

	c.Handle(e)
	c.Handle(e)
	fmt.Printf("[7] 同一事件到达两次：实际处理 %d 次\n", c.handled)
}
