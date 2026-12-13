// 31.3 生产版：真实 Redis 7.4.1 Pub/Sub 上跑两种模式。
// 计数口径与原理版一致：PUBLISH 的返回值 = 实际收到这条消息的订阅者数（投递次数）。
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

var stepNames = []string{"order_placed", "stock_reserved", "payment_succeeded", "ship_prepared", "notify_sent"}
var compensations = []string{"cancel_ship", "refund", "release_stock"}

type collector struct {
	mu    sync.Mutex
	lines []string
}

func (c *collector) add(s string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lines = append(c.lines, s)
}

func (c *collector) sorted() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := append([]string(nil), c.lines...)
	sort.Strings(out)
	return out
}

// subscribe 订阅并等 Redis 确认（Receive 返回订阅确认消息）后再发布。
func subscribe(ctx context.Context, rdb *redis.Client, channels ...string) *redis.PubSub {
	ps := rdb.Subscribe(ctx, channels...)
	if _, err := ps.Receive(ctx); err != nil {
		panic(err)
	}
	return ps
}

func psubscribe(ctx context.Context, rdb *redis.Client, patterns ...string) *redis.PubSub {
	ps := rdb.PSubscribe(ctx, patterns...)
	if _, err := ps.Receive(ctx); err != nil {
		panic(err)
	}
	return ps
}

func publish(ctx context.Context, rdb *redis.Client, ch, payload string) int64 {
	n, err := rdb.Publish(ctx, ch, payload).Result()
	if err != nil {
		panic(err)
	}
	return n
}

// ---------- 协同：发布方不认识订阅方，流程知识散在各订阅者里 ----------

func runChoreography(ctx context.Context, rdb *redis.Client, saga string) {
	prefix := "313:" + saga + ":"
	n := len(stepNames)
	fmt.Printf("--- 协同（saga=%s，Redis %s）---\n", saga, rdb.Options().Addr)

	// 审计订阅者：订阅全部事件，每步事件都多 1 个投递。
	audit := collector{}
	monitor := psubscribe(ctx, rdb, prefix+"*")
	go func() {
		for {
			msg, err := monitor.ReceiveMessage(ctx)
			if err != nil { return }
			audit.add("审计看到 " + msg.Channel[len(prefix):])
		}
	}()

	total := int64(0)
	subs := []*redis.PubSub{}
	for i, name := range stepNames {
		downstream := n - 1 - i
		for d := 0; d < downstream; d++ {
			// 下游每一步都订阅上游事件：这就是「谁都能监听谁」的具体化。
			subs = append(subs, subscribe(ctx, rdb, prefix+name))
		}
		got := publish(ctx, rdb, prefix+name, "step="+name)
		total += got
		fmt.Printf("  发布 %-18s -> 投递 %d 条（下游 %d + 审计 1）\n", name, got, downstream)
	}
	fmt.Printf("  正常流程合计投递 %d 条；编排同场景 11 条\n", total)
	for _, s := range subs { _ = s.Close() }
	_ = monitor.Close()

	// 失败阶段换一个 saga 前缀，避免把补偿消息混进上面的计数。
	failPrefix := "313:" + saga + "-fail:"
	fmt.Println("  --- 失败阶段：notify 失败，找谁补偿？---")
	audit2 := collector{}
	auditSeen := make(chan struct{}, 3)
	mon2 := psubscribe(ctx, rdb, failPrefix+"*")
	go func() {
		for {
			msg, err := mon2.ReceiveMessage(ctx)
			if err != nil { return }
			audit2.add("审计看到 " + msg.Channel[len(failPrefix):])
			auditSeen <- struct{}{}
		}
	}()

	got := publish(ctx, rdb, failPrefix+"notify.failed", "notify 失败")
	fmt.Printf("  发布 notify.failed -> 投递 %d 条（%s）\n", got, "只有审计订阅者，没有人订阅「取消发货」")

	// 支付超时看门狗与退款事件串起另外两条补偿；cancel_ship 无人触发。
	refundSub := subscribe(ctx, rdb, failPrefix+"payment.timeout")
	gotRefund := publish(ctx, rdb, failPrefix+"payment.timeout", "watchdog")
	fmt.Printf("  看门狗发布 payment.timeout -> 投递 %d 条 -> 执行 refund\n", gotRefund)
	_ = refundSub.Close()

	stockSub := subscribe(ctx, rdb, failPrefix+"refund.triggered")
	gotStock := publish(ctx, rdb, failPrefix+"refund.triggered", "refund 完成")
	fmt.Printf("  退款服务发布 refund.triggered -> 投递 %d 条 -> 执行 release_stock\n", gotStock)
	_ = stockSub.Close()

	fmt.Printf("  补偿执行 2/3 条 [refund release_stock]；漏掉 [cancel_ship]\n")
	for i := 0; i < 3; i++ { <-auditSeen } // 等审计真的收到三条，输出才可复跑
	for _, s := range audit2.sorted() { fmt.Println("  " + s) }
	_ = mon2.Close()
}

// ---------- 编排：协调者推进状态机，命令与回复点对点 ----------

func runOrchestration(ctx context.Context, rdb *redis.Client, saga string, crashAfter int, dryRun bool) {
	prefix := "313:" + saga + ":"
	stateKey := "313:state:" + saga
	fmt.Printf("--- 编排（saga=%s，Redis %s）---\n", saga, rdb.Options().Addr)
	if dryRun {
		fmt.Println("  dry-run：只打印计划，不发消息、不写状态（可退）")
		for _, s := range stepNames { fmt.Println("  计划命令 -> " + s) }
		fmt.Println("  投递 0 条，状态键未写入")
		return
	}

	start := 1
	count := int64(0)
	if v, err := rdb.HGet(ctx, stateKey, "next").Result(); err == nil {
		start, _ = strconv.Atoi(v)
		fmt.Printf("  从 Redis 读到状态 next=%d，从第 %d 步续跑（协调者曾崩溃）\n", start, start)
	} else {
		triggerSubs := subscribe(ctx, rdb, prefix+"trigger")
		got := publish(ctx, rdb, prefix+"trigger", "place_order")
		count += got
		fmt.Printf("  发布 trigger -> 投递 %d 条\n", got)
		_ = triggerSubs.Close()
	}

	for step := start; step <= len(stepNames); step++ {
		cmd := fmt.Sprintf("%scmd:%d", prefix, step)
		reply := fmt.Sprintf("%sreply:%d", prefix, step)
		worker := subscribe(ctx, rdb, cmd)
		waiter := subscribe(ctx, rdb, reply)

		// 参与方：收到命令 -> 回一条回复。发出的是「我做了什么」，不是事件广播。
		replyN := make(chan int64, 1)
		go func(c *redis.PubSub, r string, n int) {
			msg, err := c.ReceiveMessage(ctx)
			if err != nil { return }
			replyN <- publish(ctx, rdb, r, "done:"+stepNames[n-1]+":"+msg.Payload)
		}(worker, reply, step)

		gotCmd := publish(ctx, rdb, cmd, stepNames[step-1])
		if _, err := waiter.ReceiveMessage(ctx); err != nil { panic(err) }
		gotReply := <-replyN
		count += gotCmd + gotReply
		fmt.Printf("  第 %d 步 %-18s：命令投递 %d + 回复投递 %d\n", step, stepNames[step-1], gotCmd, gotReply)

		_ = rdb.HSet(ctx, stateKey, "next", step+1).Err()
		_ = worker.Close()
		_ = waiter.Close()

		if crashAfter > 0 && step == crashAfter {
			fmt.Printf("  模拟协调者在第 %d 步后崩溃（exit 3），状态 next=%d 已落 Redis\n", step, step+1)
			os.Exit(3)
		}
	}

	if start == 1 {
		fmt.Printf("  正常流程合计投递 %d 条；协同同场景 15 条\n", count)
	} else {
		fmt.Printf("  本轮续跑投递 %d 条（含 trigger 的 1 条在上次崩溃前已计）\n", count)
	}

	// notify 失败：协调者按状态机逆序发出三条补偿命令，每条都有明确收件人。
	compCount := int64(0)
	for i, name := range compensations {
		cmd := fmt.Sprintf("%scomp:%d", prefix, i)
		reply := fmt.Sprintf("%scompreply:%d", prefix, i)
		worker := subscribe(ctx, rdb, cmd)
		waiter := subscribe(ctx, rdb, reply)
		replyN := make(chan int64, 1)
		go func(c *redis.PubSub, r, payload string) {
			if _, err := c.ReceiveMessage(ctx); err != nil { return }
			replyN <- publish(ctx, rdb, r, "done:"+payload)
		}(worker, reply, name)
		got := publish(ctx, rdb, cmd, name)
		if _, err := waiter.ReceiveMessage(ctx); err != nil { panic(err) }
		gotReply := <-replyN
		compCount += got + gotReply
		fmt.Printf("  补偿命令 %-14s -> 投递 %d + 回复投递 %d\n", name, got, gotReply)
		_ = worker.Close()
		_ = waiter.Close()
	}
	fmt.Printf("  补偿执行 %d/3 条 %v，补偿阶段投递 %d 条（另计，不在 11 条内）\n", len(compensations), compensations, compCount)
}

func main() {
	addr := flag.String("addr", "127.0.0.1:56379", "Redis 地址")
	mode := flag.String("mode", "choreography", "choreography 或 orchestration")
	saga := flag.String("saga", "demo", "本次 saga 编号")
	crash := flag.Int("crash-after", 0, "编排模式：在第 N 步后模拟崩溃")
	dry := flag.Bool("dry-run", false, "编排模式：只打印计划，可退")
	flag.Parse()

	rdb := redis.NewClient(&redis.Options{Addr: *addr, DialTimeout: 2 * time.Second, ReadTimeout: 5 * time.Second})
	ctx := context.Background()
	if err := rdb.Ping(ctx).Err(); err != nil {
		fmt.Fprintf(os.Stderr, "连接 Redis 失败：%v（缺什么条件：该地址上没有 Redis 7.4.1）\n", err)
		os.Exit(1)
	}
	defer rdb.Close()

	switch strings.ToLower(*mode) {
	case "choreography":
		runChoreography(ctx, rdb, *saga)
	case "orchestration":
		runOrchestration(ctx, rdb, *saga, *crash, *dry)
	default:
		fmt.Fprintln(os.Stderr, "mode 只能是 choreography 或 orchestration")
		os.Exit(2)
	}
}
