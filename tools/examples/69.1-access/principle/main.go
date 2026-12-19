// 内存版接入语义模拟：三台设备都在离线时发布两条命令和一条保留消息，
// 只算 broker 替设备记住的三件事——clean session、离线排队（QoS 取小）、retain。
package main

import "fmt"

type session struct {
	id     string
	clean  bool
	subQoS int
	queue  []string
}

func main() {
	ss := []*session{
		{id: "gw-persist", subQoS: 1},              // clean session=false
		{id: "gw-clean", clean: true, subQoS: 1},   // clean session=true
		{id: "gw-q0", subQoS: 0},                   // 保留会话，但订阅 QoS 0
	}
	retained := map[string]string{}
	send := func(topic, payload string, pubQoS int, retain bool) {
		if retain {
			retained[topic] = payload // 只留最后一条，后来的覆盖前一条
		}
		for _, s := range ss {
			q := pubQoS
			if s.subQoS < q {
				q = s.subQoS // QoS 取小：min(发布, 订阅)
			}
			switch {
			case s.clean:
				fmt.Printf("丢弃 %-6s → %-10s 会话没保留\n", payload, s.id)
			case q == 0:
				fmt.Printf("丢弃 %-6s → %-10s 只排 QoS>0\n", payload, s.id)
			default:
				s.queue = append(s.queue, payload)
				fmt.Printf("入队 %-6s → %-10s qos=%d\n", payload, s.id, q)
			}
		}
	}
	send("dev/1001/cmd", "cmd-a", 1, false)
	send("dev/1001/cmd", "cmd-b", 1, false)
	send("dev/3003/state", "on", 0, true) // QoS 0 的保留消息：离线不排队，只存在 retained
	for _, s := range ss {                // 三台依次重连并订阅
		for _, p := range s.queue {
			fmt.Printf("补发 %-6s → %-10s\n", p, s.id)
		}
		s.queue = nil
		if p, ok := retained["dev/3003/state"]; ok {
			fmt.Printf("保留 %-6s → %-10s\n", p, s.id)
		}
	}
}