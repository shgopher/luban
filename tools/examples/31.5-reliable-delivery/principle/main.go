// 原理版：用进程内模拟把三种投递语义跑出来。
// 不依赖 MQ/数据库，go run 就能复现；固定随机种子让每次结果一模一样。
package main

import (
	"fmt"
	"math/rand"
)

const (
	n        = 20000 // 事件总数
	ackLoss  = 0.05  // ack 丢失率：处理完的确认在回程路上丢了
	crashPct = 0.02  // 消费前崩溃率：刚拿到消息、还没处理就崩了
	seed     = 20261213
)

type outcome struct {
	handled int // 业务函数被调用的次数（含重复投递）
	applied int // 真正写进业务表的次数
	dup     int // 同一事件被生效超过 1 次的额外次数
	lost    int // 最终没有生效的事件数
}

// faults 先掷出每条消息会遇到什么故障。三种语义共用同一批故障，
// 否则数字对不上，没法说"差别只来自投递策略"。
func faults(lossRate float64) (crash, ackLost []bool) {
	r := rand.New(rand.NewSource(seed))
	crash = make([]bool, n)
	ackLost = make([]bool, n)
	for i := 0; i < n; i++ {
		crash[i] = r.Float64() < crashPct
		ackLost[i] = r.Float64() < lossRate
	}
	return
}

// atMostOnce：先 ack，再处理。崩溃发生在 ack 之后 → 消息被标记已消费，永久丢失。
func atMostOnce(crash []bool) outcome {
	var o outcome
	for i := 0; i < n; i++ {
		if crash[i] { // ack 已发出，进程在处理前崩了
			o.lost++
			continue
		}
		o.handled++
		o.applied++
	}
	return o
}

// atLeastOnce：处理完再 ack。ack 丢了 broker 就重投一次（这里简化为只重投一次，
// 重投的 ack 成功）。dedupe=true 时每次写入前先查去重表。
func atLeastOnce(ackLost []bool, dedupe bool) outcome {
	var o outcome
	seen := make(map[int]bool) // 去重表：幂等键用事件编号，真实系统里放在数据库/Redis
	for i := 0; i < n; i++ {
		deliveries := 1
		if ackLost[i] {
			deliveries = 2 // ack 丢失 → 重投
		}
		for d := 0; d < deliveries; d++ {
			o.handled++
			if dedupe {
				if seen[i] {
					continue // 去重命中：重复投递被挡住，业务不再生效
				}
				seen[i] = true
			}
			o.applied++
			if d > 0 {
				o.dup++
			}
		}
	}
	if dedupe {
		// 重复投递仍发生（handled 不变），但业务只生效一次
		o.applied, o.dup = n, 0
	}
	return o
}

func row(name string, o outcome) {
	fmt.Printf("%-28s %8d %8d %8d %8d\n", name, o.handled, o.applied, o.dup, o.lost)
}

func main() {
	crash, ackLost := faults(ackLoss)
	fmt.Printf("== 1. %d 条事件，ack 丢失 %.0f%%，消费前崩溃 %.0f%% ==\n", n, ackLoss*100, crashPct*100)
	fmt.Println("语义                          处理次数  生效次数     重复     丢失")
	row("at-most-once（先ack）", atMostOnce(crash))
	row("at-least-once（无幂等）", atLeastOnce(ackLost, false))
	row("at-least-once + 幂等", atLeastOnce(ackLost, true))

	fmt.Println("\n== 2. 重复量随 ack 丢失率近似线性（无幂等）==")
	fmt.Println("ack丢失率   处理次数  生效次数     重复     丢失")
	for _, rate := range []float64{0.05, 0.10, 0.20} {
		_, lostAck := faults(rate)
		o := atLeastOnce(lostAck, false)
		fmt.Printf("%8.0f%% %10d %10d %8d %8d\n", rate*100, o.handled, o.applied, o.dup, o.lost)
	}
}
