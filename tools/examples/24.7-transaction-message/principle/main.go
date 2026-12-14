package main

import "fmt"

const (
	prepared   = "PREPARED"
	committed  = "COMMITTED"
	rolledBack = "ROLLED_BACK"
	discarded  = "DISCARDED"
)

// halfMsg 是 Broker 里那条「消费者看不见」的半消息；state 决定它何时可见。
type halfMsg struct {
	id, state string
	checks    int
}

// txLog 是生产者本地事务表：回查唯一能问的地方。这里用 map 代替数据库，生产版换成 MySQL。
var txLog = map[string]string{}

const maxChecks = 3 // 真实 Broker 默认 15；这里缩到 3 便于一次跑完

// checkBack 模拟 Broker 的一次定时回查：读本地事务表，决定转正 / 丢弃 / 再等一轮。
func checkBack(h *halfMsg) {
	h.checks++
	switch txLog[h.id] {
	case committed:
		h.state = committed
		fmt.Printf("  ↻ 第%d次回查 %s：本地已提交 → 转正，消费者可见\n", h.checks, h.id)
	case rolledBack:
		h.state = rolledBack
		fmt.Printf("  ↻ 第%d次回查 %s：本地已回滚 → 丢弃\n", h.checks, h.id)
	default: // 表里查不到 = UNKNOWN
		if h.checks >= maxChecks {
			h.state = discarded
			fmt.Printf("  ↻ 第%d次回查 %s：仍 UNKNOWN，超上限 → 丢弃 + 告警\n", h.checks, h.id)
		} else {
			fmt.Printf("  ↻ 第%d次回查 %s：仍 UNKNOWN → 等下一轮\n", h.checks, h.id)
		}
	}
}

func sendHalf(id string) *halfMsg {
	fmt.Printf("  ① 半消息 %s 落盘，消费者不可见\n", id)
	return &halfMsg{id: id, state: prepared}
}

func main() {
	fmt.Println("场景1 正常两段提交")
	h1 := sendHalf("m1")
	txLog["m1"] = committed
	h1.state = committed // 生产者自己发来 COMMIT，不必回查
	fmt.Printf("  ② 收到 COMMIT → %s 转正，消费者可见\n", h1.id)

	fmt.Println("\n场景2 确认丢了，靠回查转正")
	h2 := sendHalf("m2")
	txLog["m2"] = committed
	checkBack(h2) // 本地事务已完成，只是确认包没到 Broker

	fmt.Println("\n场景3 本地回滚，回查丢弃")
	h3 := sendHalf("m3")
	txLog["m3"] = rolledBack
	checkBack(h3)

	fmt.Println("\n场景4 始终 UNKNOWN，回查超限")
	h4 := sendHalf("m4")
	for i := 0; i < maxChecks; i++ {
		checkBack(h4)
	}
}
