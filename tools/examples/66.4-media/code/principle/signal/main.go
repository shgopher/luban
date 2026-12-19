// 原理版：单通话信令状态机（纯 Go 标准库，不连数据库、不连 Redis）
// 验证了四件事：call_id 幂等、抢答 CAS、旧 seq 丢弃、振铃超时。
// 跑法：go run ./principle/signal
package main

import "fmt"

type State string

const (
	IDLE       State = "IDLE"
	CALLING    State = "CALLING"
	RINGING    State = "RINGING"
	CONNECTING State = "CONNECTING"
	CONNECTED  State = "CONNECTED"
	ENDED      State = "ENDED"
)

type Call struct {
	ID     string
	State  State
	Seq    int    // 已处理的最大信令序号，用来丢弃乱序旧包
	By     string // 哪个设备接听了这通电话
	Reason string // 为什么结束：hangup / ring_timeout
}

type Hub struct {
	calls map[string]*Call
}

type Msg struct {
	Type   string // invite / ringing / answer / hangup / timeout
	CallID string
	Seq    int
	From   string
	Device string
}

// Apply 处理一条信令：先查 call_id 是否存在，再校验 seq，最后按状态做迁移。
// 同一 call_id 的并发请求由调用方串行送进来（单通话 actor），所以这里不加锁。
func (h *Hub) Apply(m Msg) string {
	c, ok := h.calls[m.CallID]
	if !ok {
		if m.Type != "invite" {
			return "忽略：未知 call_id"
		}
		h.calls[m.CallID] = &Call{ID: m.CallID, State: CALLING, Seq: m.Seq, By: m.From}
		return "CALLING 新通话已创建"
	}
	if m.Seq <= c.Seq { // 乱序到达的旧消息：迟到的 answer 不能把已建立通话改回去
		return fmt.Sprintf("%s 旧 seq 丢弃（已处理 seq=%d）", c.State, c.Seq)
	}
	c.Seq = m.Seq
	switch m.Type {
	case "invite": // 同一个 call_id 重复 invite：幂等返回已有状态，不新建第二通
		return fmt.Sprintf("%s 幂等：返回已有状态，不新建", c.State)
	case "ringing":
		if c.State == CALLING {
			c.State = RINGING
			return "RINGING 被叫开始振铃"
		}
		return fmt.Sprintf("%s 状态不允许 ringing", c.State)
	case "answer": // 条件更新：只有 RINGING 才能变成 CONNECTING，后到者拿 409
		if c.State != RINGING {
			return fmt.Sprintf("%s 409 已被 %s 接听", c.State, c.By)
		}
		c.State, c.By = CONNECTING, m.Device
		return fmt.Sprintf("CONNECTING 设备 %s 抢答成功", m.Device)
	case "hangup":
		c.State, c.Reason = ENDED, "hangup"
		return "ENDED 归档，封口"
	case "timeout":
		c.State, c.Reason = ENDED, "ring_timeout"
		return "ENDED RINGING 超时，自动 cancel"
	}
	return "未知消息，忽略"
}

func main() {
	h := &Hub{calls: map[string]*Call{}}
	msgs := []Msg{
		{Type: "invite", CallID: "c_1", Seq: 1, From: "u_1001"},
		{Type: "invite", CallID: "c_1", Seq: 2, From: "u_1001"}, // 客户端双击/重试
		{Type: "ringing", CallID: "c_1", Seq: 3, From: "u_1002"},
		{Type: "answer", CallID: "c_1", Seq: 4, From: "u_1002", Device: "dev-A"},
		{Type: "answer", CallID: "c_1", Seq: 5, From: "u_1002", Device: "dev-B"}, // 第二台设备同时按接听
		{Type: "answer", CallID: "c_1", Seq: 2, From: "u_1002", Device: "dev-B"}, // 乱序旧包
		{Type: "hangup", CallID: "c_1", Seq: 6, From: "u_1001"},
		{Type: "invite", CallID: "c_2", Seq: 1, From: "u_1001"},
		{Type: "ringing", CallID: "c_2", Seq: 2, From: "u_1002"},
		{Type: "timeout", CallID: "c_2", Seq: 3, From: "server"},
	}
	fmt.Println("== 信令输入（按服务端收到顺序）==")
	for i, m := range msgs {
		fmt.Printf("#%-2d %-4s %-7s seq=%-2d -> %s\n", i+1, m.CallID, m.Type, m.Seq, h.Apply(m))
	}
	fmt.Println("\n== 最终状态 ==")
	fmt.Printf("通话数=%d  c_1=%s(%s, answered_by=%s)  c_2=%s(%s)\n",
		len(h.calls), h.calls["c_1"].State, h.calls["c_1"].Reason, h.calls["c_1"].By,
		h.calls["c_2"].State, h.calls["c_2"].Reason)
}
