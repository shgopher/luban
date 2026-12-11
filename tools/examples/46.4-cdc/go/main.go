package main

import "fmt"

// 源库真实发生的六次变更，按提交顺序排好（对应 binlog 里递增的位点 pos）。
// 一次变更 = 一条事件；轮询看不到"一条"，只能看到"某一刻每行长什么样"。
type Event struct {
	pos int
	ts  int    // 秒
	id  int    // 主键
	op  string // c=创建 u=更新 d=删除
	val string // 这一行的状态列（after 镜像）
}

var logEvents = []Event{
	{1, 0, 1001, "c", "created"},
	{2, 1, 1001, "u", "paid"},
	{3, 2, 1001, "u", "cancelled"},
	{4, 3, 1002, "c", "created"},
	{5, 4, 1002, "u", "paid"},
	{6, 6, 1002, "u", "shipped"},
}

// 轮询型：每 interval 秒查一次 WHERE updated_at > last，只拿到每行的最终状态。
func poll(interval, until int) {
	seen := map[int]string{}
	migrations := 0
	for t := interval; t <= until; t += interval {
		// 这一轮查询看到的快照：每行取 ts<=t 的最后一次变更
		cur := map[int]string{}
		for _, e := range logEvents {
			if e.ts <= t {
				cur[e.id] = e.val
			}
		}
		for id, v := range cur {
			if old, ok := seen[id]; ok && old != v {
				migrations++
				fmt.Printf("  轮询 t=%2ds  %d: %s → %s\n", t, id, old, v)
			}
		}
		seen = cur
	}
	fmt.Printf("  轮询共观测到 %d 次状态迁移（每行只留最终态）\n", migrations)
}

// 日志型：从位点 from 开始重放，每条事件都交给下游一次。
func replay(from, to int, apply func(Event)) {
	for _, e := range logEvents {
		if e.pos >= from && e.pos <= to {
			apply(e)
		}
	}
}

func main() {
	fmt.Println("源库：2 行订单，6 次变更，全部落在 0–6 秒内")
	fmt.Println()

	fmt.Println("== A. 查询型（每 5 秒轮询 updated_at）==")
	poll(5, 10)

	fmt.Println()
	fmt.Println("== B. 日志型（按位点重放，每条都交付）==")
	replay(1, 6, func(e Event) {
		fmt.Printf("  事件 pos=%d t=%ds %d: %s\n", e.pos, e.ts, e.id, e.val)
	})

	fmt.Println()
	fmt.Println("== C. 快照 + 增量：位点对齐 vs 从 0 重放 ==")
	snapshot := map[int]string{1001: "cancelled", 1002: "paid"} // t=5s 那一刻的全量快照
	lastPos := 5                                                // 快照对应的位点
	fmt.Printf("  快照（t=5s）拿到 %d 行，位点 pos=%d\n", len(snapshot), lastPos)
	fmt.Println("  正确做法：从 pos=6 接着重放")
	replay(lastPos+1, 6, func(e Event) {
		fmt.Printf("    应用 pos=%d %d: %s\n", e.pos, e.id, e.val)
	})
	fmt.Println("  错误做法：快照之后从 pos=1 重放，下游看到状态倒退")
	replay(1, 6, func(e Event) {
		fmt.Printf("    应用 pos=%d %d: %s\n", e.pos, e.id, e.val)
	})

	fmt.Println()
	fmt.Println("== D. 至少一次 + 下游幂等：pos=2 之后崩过一次 ==")
	upsert := map[int]string{}
	appendRows := 0
	count := func(e Event) {
		upsert[e.id] = e.val // 按主键覆盖：幂等
		appendRows++         // 追加一行历史：不幂等
	}
	replay(1, 2, count)  // 崩溃前处理到 pos=2
	replay(2, 6, count)  // 重启从 pos=2 重放，pos=2 被投递两次
	fmt.Printf("  按主键 upsert：%d 行 %v\n", len(upsert), upsert)
	fmt.Printf("  追加历史表：%d 行（pos=2 重复投递了一次）\n", appendRows)
}
