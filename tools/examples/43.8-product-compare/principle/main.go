// 43.8 原理版：把“选型”写成一条可执行的规则链——每个条件只判一个维度的模型差异
package main

import "fmt"

type need struct {
	name    string
	tps     int  // 峰值消息量
	ordered bool // 需要严格顺序
	delay   bool // 需要延迟消息
	tx      bool // 需要事务消息（半消息/回查）
	replay  bool // 需要回放历史
	light   bool // 追求极简/边缘部署
}

var scenarios = []need{
	{"日志采集 / 埋点", 500_000, false, false, false, true, false},
	{"订单事件（含事务）", 5_000, true, false, true, false, false},
	{"30 分钟后提醒", 1_000, false, true, false, false, false},
	{"IoT 遥测", 200_000, false, false, false, false, false},
	{"边缘节点通知", 2_000, false, false, false, false, true},
	{"简单业务解耦", 500, false, false, false, false, false},
}

func recommend(n need) (string, string) {
	switch {
	case n.light:
		return "NATS", "极简、低资源，适合边缘/通知类"
	case n.tx:
		return "RocketMQ", "半消息 + 回查是内置能力，Kafka 要自己实现"
	case n.delay:
		return "RocketMQ", "内置延迟级别；RabbitMQ 需 TTL+DLX 组合"
	case n.replay && n.tps > 100_000:
		return "Kafka", "分区日志 + 按时间保留，回放与吞吐都最强"
	case n.ordered && n.tps > 100_000:
		return "Kafka", "分区内顺序 + 高吞吐；注意 key 倾斜"
	case n.tps < 10_000:
		return "RabbitMQ", "低延迟、路由灵活、运维简单，规模不大时最省心"
	default:
		return "Kafka", "吞吐足够、生态最广，后续加流处理也顺"
	}
}

func main() {
	fmt.Printf("%-22s %-10s %-10s %-8s %-6s %-6s %-6s %s\n",
		"场景", "峰值tps", "顺序", "延迟", "事务", "回放", "轻量", "推荐")
	for _, n := range scenarios {
		p, why := recommend(n)
		fmt.Printf("%-22s %-10d %-10v %-8v %-6v %-6v %-6v %s（%s）\n",
			n.name, n.tps, n.ordered, n.delay, n.tx, n.replay, n.light, p, why)
	}
}
