// 原理层：不装任何后端，只用内存里的三个「信号容器」回答同一个问题——
// 线上有人说「下单慢」，指标、链路、日志分别能告诉你什么、不能告诉你什么。
//
// 1000 个请求里 30 个走了慢路径（写 order_audit 时等行锁 2.28s）；
// 指标在写入时就聚合掉了「这一次」，链路留下树但没有原因，日志有原因但要靠 trace_id 缝合。
package main

import "fmt"

const (
	total     = 1000
	slowCount = 30
	fastMs    = 40
	slowMs    = 2400
	bucketMs  = 2000 // 慢请求落在 (2000ms, 2500ms] 这个桶
)

// span 是一个最小链路节点：名字 + 耗时，没有后端、没有 exporter。
type span struct {
	name string
	ms   int
}

func main() {
	// ① 指标：写入前就聚合成「计数 + 桶」，原始请求不再存在。
	var sum int
	slow := 0
	cum := map[int]int{} // 桶上界 -> 累计个数
	edges := []int{50, 100, 200, 500, 1000, 2000, 2500, 5000}
	for i := 0; i < total; i++ {
		d := fastMs
		if i < slowCount {
			d = slowMs
			slow++
		}
		sum += d
		for _, e := range edges {
			if d <= e {
				cum[e]++
			}
		}
	}
	// P99 = 第 990 个（1 起）请求的耗时。指标只知道它落在哪个桶里，
	// 桶内按线性插值估：2000 + 500 × (990-970)/(1000-970)。
	prev, cur := cum[2000], cum[2500]
	p99 := bucketMs + 500*(990-prev)/(cur-prev)

	fmt.Printf("模拟 %d 个请求：%d 个 %dms，%d 个 %dms\n\n", total, total-slowCount, fastMs, slowCount, slowMs)
	fmt.Println("① 指标（写入前聚合，样本已不可找回）")
	fmt.Printf("   平均耗时   = %d ÷ %d = %.1fms\n", sum, total, float64(sum)/total)
	fmt.Printf("   P99        ≈ %dms（落在 (%dms, 2500ms] 桶，真实值 %dms，误差 -%.1f%%）\n",
		p99, bucketMs, slowMs, (float64(slowMs)-float64(p99))/float64(slowMs)*100)
	fmt.Printf("   慢请求占比 = %d%%\n", slow*100/total)
	fmt.Println("   能回答：有没有事、多严重、从几点起")
	fmt.Println("   答不了：是哪一笔请求、慢在哪一跳")

	// ② 链路：只保留被采样到的树。5% 采样 = 50 棵，慢请求按同比例向上取整。
	sampled := total * 5 / 100
	sampledSlow := (slowCount*5 + 99) / 100
	fmt.Printf("\n② 链路（采样 5%%，%d 棵 trace，其中 %d 棵是慢请求）\n", sampled, sampledSlow)
	tree := []span{
		{"POST /checkout", 2400},
		{"  order.create", 2390},
		{"    db.insert orders", 8},
		{"    db.update order_audit", 2280},
		{"    payment.charge", 60},
	}
	for _, s := range tree {
		fmt.Printf("   %-28s %5dms\n", s.name, s.ms)
	}
	fmt.Println("   trace_id = 4bf92f3577b34da6a3ce929d0e0e4736")
	fmt.Println("   能回答：哪一笔、慢在哪一跳")
	fmt.Println("   答不了：这一跳为什么慢（span 只有名字和耗时）")

	// ③ 日志：同一条 trace 的几行，靠 trace_id 过滤出来。
	fmt.Println("\n③ 日志（按 trace_id 过滤）")
	logs := []string{
		`{"msg":"checkout start","trace_id":"4bf9...4736","user":"u-1042"}`,
		`{"msg":"order created","trace_id":"4bf9...4736","order_id":"o-88213"}`,
		`{"msg":"db update slow","trace_id":"4bf9...4736","table":"order_audit","wait_ms":2280}`,
		`{"msg":"checkout done","trace_id":"4bf9...4736","ms":2400,"code":200}`,
	}
	for _, l := range logs {
		fmt.Println("   " + l)
	}
	fmt.Println("   能回答：为什么慢（在等 order_audit 的行锁）")

	// 拼不上的那一行：数据库慢日志默认没有 trace_id，只能靠时间猜。
	fmt.Println("\n   拼不上的一行（没有 trace_id）：")
	fmt.Println(`   {"msg":"slow query","sql":"UPDATE order_audit ...","ms":2280}`)
	fmt.Println("   → 只能靠「同一秒」去猜它属于哪一笔，请求一多就猜不准")

	// 指标给不出「哪一笔」，链路给不出「为什么」，日志给不出「多严重」：
	// 三个信号不是三套系统，是一条证据链上的三段。}
}
