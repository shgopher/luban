// 24.11 原理版：三条载体共用同一套「三步骨架」。
// 只回答一个问题——事件存在哪，可靠性就来自哪；重复的代价由谁承担。
// 不连任何外部组件，用 []event 分别表示三种载体里取出的事件流。
package main

import "fmt"

type event struct {
	id    string // 事件 ID
	bizOK bool   // 回查关键事务的结果：业务是否真的成功
}

// skeleton 是三条载体共用的三步：回查 → 顺序执行 → 幂等挡重复。
// seen 是下游的幂等表（真实系统里是一张带唯一索引的表），按事件 ID 去重。
// returns 真正执行了几个子事务。
func skeleton(events []event) int {
	seen := map[string]bool{} // 下游幂等表，进程内示意
	done := 0
	for _, e := range events {
		if !e.bizOK {
			fmt.Printf("  事件 %s：回查关键事务=失败 → 丢弃（幽灵事件）\n", e.id)
			continue
		}
		if seen[e.id] {
			fmt.Printf("  事件 %s：幂等表命中 → 跳过（重复投递）\n", e.id)
			continue
		}
		seen[e.id] = true
		fmt.Printf("  事件 %s：回查=成功、幂等未命中 → 执行子事务\n", e.id)
		done++
	}
	return done
}

func main() {
	fmt.Println("=== 三条载体，同一套三步骨架 ===\n")

	// 载体① 内存队列：事件放进程内存，回查正常，但进程崩溃=事件全丢。
	fmt.Println("[① 内存队列] 写入 3 条事件后进程崩溃、重启：")
	memBefore := []event{
		{id: "o-1", bizOK: true},
		{id: "o-2", bizOK: false}, // 业务回滚
		{id: "o-3", bizOK: true},
	}
	fmt.Printf("  崩溃前队列里 %d 条；进程一挂，队列清零 → 重启后 %d 条\n", len(memBefore), 0)
	fmt.Println("  监测服务拿到 0 条，无从回查：")
	fmt.Printf("  → 实际执行 %d 个子事务\n", skeleton(nil))

	// 载体② 数据库日志：提交才落日志；回滚的事件根本不进日志。
	fmt.Println("\n[② 数据库日志 CDC] 3 条业务写，其中 o-2 回滚：")
	// 模拟 binlog：只有提交的事务才被记进去；位点回退会让 o-3 重放一次。
	log := []event{
		{id: "o-1", bizOK: true},
		// o-2 回滚，日志里没有它
		{id: "o-3", bizOK: true},
		{id: "o-3", bizOK: true}, // 位点回退导致重放，靠下游幂等挡住
	}
	fmt.Printf("  binlog 里只有 %d 条（o-2 回滚，没有事件；o-3 因位点回退出现 2 次）\n", len(log))
	fmt.Println("  监测服务逐条回查 + 幂等：")
	fmt.Printf("  → 实际执行 %d 个子事务\n", skeleton(log))

	// 载体③ MQ：事件写进 Broker，多消费者 / 重试导致重复投递。
	fmt.Println("\n[③ MQ 事件源] 事件写进 Broker，o-1 被重复投递 2 次：")
	mq := []event{
		{id: "o-1", bizOK: true},
		{id: "o-1", bizOK: true}, // 重复投递，靠幂等挡住
		{id: "o-2", bizOK: false}, // 业务回滚的幽灵事件
	}
	fmt.Println("  监测服务逐条回查 + 幂等：")
	fmt.Printf("  → 实际执行 %d 个子事务\n", skeleton(mq))

	fmt.Println("\n=== 结论：骨架相同，差异只在事件活不活得下来、重复由谁挡 ===")
}
