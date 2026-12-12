package main

import "fmt"

// 一个 tick = 1ms，主库每 tick 提交 2 条，共 400 条。
const ticks, perTick = 200, 2

type replica struct {
	name              string
	lag, rate         int // 网络落后几条；每 tick 能重做几条
	received, applied int // 已写 relay log；已重做，对读可见
}

func fresh() []*replica {
	return []*replica{{"A", 4, 3, 0, 0}, {"B", 10, 2, 0, 0}, {"C", 2, 1, 0, 0}}
}

func run(semi bool) {
	reps := fresh()
	for t := 0; t < ticks; t++ {
		sent := (t + 1) * perTick
		fast := reps[0]
		for _, r := range reps[1:] {
			if r.lag < fast.lag {
				fast = r
			}
		}
		for _, r := range reps {
			// 半同步下最快的从库回 ACK：它收到全部事务，其他从库照旧落后。
			if semi && r == fast {
				r.received = sent
			} else if v := sent - r.lag; v > r.received {
				r.received = v
			}
			if gap := r.received - r.applied; gap > r.rate {
				r.applied += r.rate
			} else {
				r.applied = r.received
			}
		}
	}
	label := "异步复制：主库提交即返回，不等从库"
	if semi {
		label = "半同步复制：主库等 1 个从库 ACK 才返回（每条 +1 次 RTT）"
	}
	fmt.Println("--------------------------------------------------")
	fmt.Println(label)
	best := reps[0]
	for _, r := range reps[1:] {
		if r.received > best.received || (r.received == best.received && r.applied > best.applied) {
			best = r
		}
	}
	for _, r := range reps {
		fmt.Printf("  从库%s：received=%-3d applied=%-3d（重做速率 %d 条/tick）\n", r.name, r.received, r.applied, r.rate)
	}
	fmt.Printf("  选 GTID 最全的从库%s 提升为新主：丢失 %d 条，切换后需先重做 %d 条才能对外写\n",
		best.name, ticks*perTick-best.received, best.received-best.applied)
	fmt.Print("  其他从库改指向新主后，还需重做各自缺口：")
	for _, r := range reps {
		if r != best {
			fmt.Printf(" %s=%d 条", r.name, best.received-r.applied)
		}
	}
	fmt.Println()
}

func main() {
	run(false)
	run(true)
	fmt.Println("--------------------------------------------------")
	fmt.Println("异步：RPO = 丢 2 条（约 1ms 的写入）；半同步：RPO = 0，代价是每条提交多一次 RTT。")
	fmt.Println("注意半同步只保证「有副本收到」，不保证「已重做」——切换时仍要先追 relay log。")
}
