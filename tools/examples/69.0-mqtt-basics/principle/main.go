// 内存版 MQTT broker：只演示四件事——主题过滤器怎么匹配、QoS 怎么取小、
// 丢一次确认后 QoS 1 会重复执行而 QoS 2 不会、离线时哪些消息能补发。
// 不碰网络，go run . 就能跑。
package main

import (
	"fmt"
	"strings"
)

// matchFilter 判断某个订阅过滤器能否收到一条具体主题的消息。
// 规则来自 MQTT 3.1.1 第 4.7 节：'+' 恰好一层，'#' 余下所有层且必须是最后一层。
func matchFilter(filter, topic string) bool {
	f := strings.Split(filter, "/")
	t := strings.Split(topic, "/")
	for i, seg := range f {
		if seg == "#" {
			return i == len(f)-1 // '#' 吞掉余下所有层，包括「一层都不剩」
		}
		if i >= len(t) {
			return false
		}
		if seg != "+" && seg != t[i] {
			return false
		}
	}
	return len(f) == len(t)
}

func qosMin(a, b byte) (byte, bool) { // 第二个返回值表示是否被订阅端降级（订阅 QoS 比发布 QoS 低）
	if a < b {
		return a, false
	}
	return b, b < a
}

type msg struct {
	topic, payload string
	qos            byte
}

type session struct {
	clientID string
	clean    bool // clean session：断开即销毁会话和离线队列
	online   bool
	filter   string
	subQoS   byte
	queue    []msg // 离线期间攒下的 QoS>0 消息
	seen     map[uint16]bool
	log      []string
}

func (s *session) deliver(m msg, pid uint16, dup bool) {
	if m.qos == 2 {
		if s.seen[pid] {
			s.log = append(s.log, fmt.Sprintf("  %s: 收到重复 PUBLISH(id=%d, DUP=1) → 已执行过，丢弃", s.clientID, pid))
			return
		}
		s.seen[pid] = true
	}
	mark := ""
	if dup {
		mark = " DUP=1"
	}
	s.log = append(s.log, fmt.Sprintf("  %s: 执行 %s=%s (qos%d%s)", s.clientID, m.topic, m.payload, m.qos, mark))
}

type broker struct{ sessions []*session }

// publish 按 min(发布 QoS, 订阅 QoS) 投递；dropAck=true 表示「确认包在路上丢了」。
func (b *broker) publish(m msg, dropAck bool) {
	var pid uint16 = 7
	for _, s := range b.sessions {
		if !matchFilter(s.filter, m.topic) {
			continue
		}
		d, _ := qosMin(m.qos, s.subQoS)
		m2 := msg{m.topic, m.payload, d}

		if !s.online { // 设备不在线
			if d > 0 && !s.clean {
				s.queue = append(s.queue, m2) // 持久会话：QoS 1/2 进离线队列
			}
			continue
		}
		s.deliver(m2, pid, false)
		switch d {
		case 1: // PUBACK 没回来：broker 带同一个包号 + DUP=1 重发；QoS 1 订阅端不按包号去重 → 执行两次
			if dropAck {
				s.deliver(m2, pid, true)
			}
		case 2: // PUBREC 没回来：broker 用同一个包号重发，订阅端按包号丢弃
			if dropAck {
				s.deliver(m2, pid, true)
			}
		}
	}
}

func (s *session) reconnect() {
	s.online = true
	if len(s.queue) > 0 {
		s.log = append(s.log, fmt.Sprintf("  %s: 重连，补发离线队列 %d 条", s.clientID, len(s.queue)))
		for _, m := range s.queue {
			s.deliver(m, 7+uint16(len(s.log)), false)
		}
		s.queue = nil
	}
}

func main() {
	fmt.Println("① 过滤器 × 主题 的匹配矩阵")
	for _, f := range []string{"home/+/temp", "home/#", "home/room1/temp"} {
		for _, t := range []string{"home", "home/room1/temp", "home/room1/temp/raw"} {
			fmt.Printf("  %-18s × %-20s → %v\n", f, t, matchFilter(f, t))
		}
	}

	fmt.Println("\n② 一条 qos2 发布，三个订阅者各拿到什么 QoS（取小）")
	b := &broker{sessions: []*session{
		{clientID: "sub-q0", filter: "home/+/temp", subQoS: 0, online: true, seen: map[uint16]bool{}},
		{clientID: "sub-q1", filter: "home/+/temp", subQoS: 1, online: true, seen: map[uint16]bool{}},
		{clientID: "sub-q2", filter: "home/#", subQoS: 2, online: true, seen: map[uint16]bool{}},
	}}
	b.publish(msg{"home/room1/temp", "26.5", 2}, false)
	for _, s := range b.sessions {
		fmt.Println(strings.Join(s.log, "\n"))
	}

	fmt.Println("\n③ QoS 1 + PUBACK 丢一次：同一条命令执行两次")
	b1 := &broker{sessions: []*session{{clientID: "device", filter: "home/room1/cmd", subQoS: 1, online: true, seen: map[uint16]bool{}}}}
	b1.publish(msg{"home/room1/cmd", "reboot", 1}, true)
	fmt.Println(strings.Join(b1.sessions[0].log, "\n"))

	fmt.Println("\n④ QoS 2 + PUBREC 丢一次：同一条命令只执行一次")
	b2 := &broker{sessions: []*session{{clientID: "device", filter: "home/room1/cmd", subQoS: 2, online: true, seen: map[uint16]bool{}}}}
	b2.publish(msg{"home/room1/cmd", "reboot", 2}, true)
	fmt.Println(strings.Join(b2.sessions[0].log, "\n"))

	fmt.Println("\n⑤ 设备离线期间连发 3 条 qos1，重连后看队列")
	keep := &session{clientID: "dev-keep", filter: "home/room1/cmd", subQoS: 1, clean: false, seen: map[uint16]bool{}}
	drop := &session{clientID: "dev-drop", filter: "home/room2/cmd", subQoS: 1, clean: true, seen: map[uint16]bool{}}
	b3 := &broker{sessions: []*session{keep, drop}}
	for i := 1; i <= 3; i++ {
		b3.publish(msg{"home/room1/cmd", fmt.Sprintf("cmd-%d", i), 1}, false)
		b3.publish(msg{"home/room2/cmd", fmt.Sprintf("cmd-%d", i), 1}, false)
	}
	keep.reconnect()
	fmt.Println(strings.Join(keep.log, "\n"))
	drop.reconnect()
	if len(drop.log) == 0 {
		fmt.Println("  dev-drop(clean session): 重连后 0 条 —— 会话在断开时就被销毁了")
	}
}
