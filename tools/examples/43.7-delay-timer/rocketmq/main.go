// 43.7 生产版一：RocketMQ 5.3.1 上的延迟消息与定时消息
//
// 五个模式，对应正文里的五段证据：
//
//	-mode levels   按 DELAY 档位（1s/5s/10s/30s）发消息，量实际误差
//	-mode timer    用 TIMER_DELIVER_MS 发“任意时刻”的定时消息（7s / 45s / 65s，都不在档位表里）
//	-mode limit    发一条 3 天和 4 天后的定时消息，撞 timerMaxDelaySec=259200（3 天）
//	-mode burst    200 条消息同一秒到期，量它们到达时刻的分散程度（整点尖峰）
//	-mode restart  发一条 75 秒后的定时消息，等人重启 broker，看它还在不在
//
// 运行前需要：RocketMQ 5.3.1 nameserver(127.0.0.1:9876) + broker(127.0.0.1:10911)，
// topic delay-437 已预建（见 run-rocketmq.sh）。
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/apache/rocketmq-client-go/v2"
	"github.com/apache/rocketmq-client-go/v2/consumer"
	"github.com/apache/rocketmq-client-go/v2/primitive"
	"github.com/apache/rocketmq-client-go/v2/producer"
)

const (
	namesrvAddr = "127.0.0.1:9876"
	topic       = "delay-437"
)

// RocketMQ 4.x 起固定的 18 个延迟档位，下标即 level（0 不用）
var levelTable = []time.Duration{
	0,
	1 * time.Second, 5 * time.Second, 10 * time.Second, 30 * time.Second,
	1 * time.Minute, 2 * time.Minute, 3 * time.Minute, 4 * time.Minute,
	5 * time.Minute, 6 * time.Minute, 7 * time.Minute, 8 * time.Minute,
	9 * time.Minute, 10 * time.Minute, 20 * time.Minute, 30 * time.Minute,
	1 * time.Hour, 2 * time.Hour,
}

// 一条消息的记账：发出时刻、期望到期时刻、实际到达时刻
type plan struct {
	key    string
	sentAt time.Time
	wantAt time.Time
	gotAt  time.Time
	props  map[string]string
	got    bool
}

var (
	mu    sync.Mutex
	plans = map[string]*plan{}
	order []string
)

func record(key string, sentAt, wantAt time.Time) {
	mu.Lock()
	defer mu.Unlock()
	plans[key] = &plan{key: key, sentAt: sentAt, wantAt: wantAt}
	order = append(order, key)
}

func markArrived(key string, props map[string]string) {
	mu.Lock()
	defer mu.Unlock()
	if p, ok := plans[key]; ok && !p.got {
		p.got = true
		p.gotAt = time.Now()
		p.props = props
	}
}

// 起一个 push consumer：从最早位置读，收到就记账；verbose 时打印 broker 补的属性
func startConsumer(verbose bool) (rocketmq.PushConsumer, error) {
	c, err := rocketmq.NewPushConsumer(
		consumer.WithNameServer([]string{namesrvAddr}),
		consumer.WithGroupName("g-delay-437"),
		consumer.WithConsumeFromWhere(consumer.ConsumeFromFirstOffset),
	)
	if err != nil {
		return nil, err
	}
	if err := c.Subscribe(topic, consumer.MessageSelector{},
		func(ctx context.Context, msgs ...*primitive.MessageExt) (consumer.ConsumeResult, error) {
			for _, m := range msgs {
				key := string(m.Body)
				markArrived(key, m.GetProperties())
				if verbose {
					fmt.Printf("  收到 %-18s broker 补的属性：ENQUEUE_MS=%s DELIVER_MS=%s DEQUEUE_MS=%s\n",
						key, m.GetProperty("TIMER_ENQUEUE_MS"), m.GetProperty("TIMER_DELIVER_MS"),
						m.GetProperty("TIMER_DEQUEUE_MS"))
				}
			}
			return consumer.ConsumeSuccess, nil
		}); err != nil {
		return nil, err
	}
	if err := c.Start(); err != nil {
		return nil, err
	}
	return c, nil
}

func newProducer() (rocketmq.Producer, error) {
	return rocketmq.NewProducer(
		producer.WithNameServer([]string{namesrvAddr}),
		producer.WithGroupName("p-delay-437"),
		producer.WithRetry(1),
	)
}

func report() {
	mu.Lock()
	defer mu.Unlock()
	fmt.Printf("%-20s %-10s %-12s %-10s\n", "消息", "设定延迟", "实际延迟", "误差")
	var errs []float64
	for _, k := range order {
		p := plans[k]
		want := p.wantAt.Sub(p.sentAt).Round(100 * time.Millisecond)
		if !p.got {
			fmt.Printf("%-20s %-10s %-12s %-10s\n", k, want, "未到达", "-")
			continue
		}
		got := p.gotAt.Sub(p.sentAt).Round(100 * time.Millisecond)
		diff := p.gotAt.Sub(p.wantAt).Seconds()
		errs = append(errs, diff)
		fmt.Printf("%-20s %-10s %-12s %+.2fs\n", k, want, got, diff)
	}
	if len(errs) > 0 {
		sort.Float64s(errs)
		sum := 0.0
		for _, e := range errs {
			sum += e
		}
		fmt.Printf("\n到达 %d 条：平均 %+.2fs / 最小 %+.2fs / 最大 %+.2fs\n",
			len(errs), sum/float64(len(errs)), errs[0], errs[len(errs)-1])
	}
}

func waitAll(maxWait time.Duration) {
	deadline := time.After(maxWait)
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-deadline:
			return
		case <-tick.C:
			mu.Lock()
			all := len(plans) > 0
			for _, p := range plans {
				if !p.got {
					all = false
				}
			}
			mu.Unlock()
			if all {
				return
			}
		}
	}
}

func main() {
	mode := flag.String("mode", "levels", "levels | timer | limit | burst | restart")
	wait := flag.Duration("wait", 0, "最多等多久（默认按模式自动算）")
	flag.Parse()

	switch *mode {
	case "levels":
		runLevels(wait)
	case "timer":
		runTimer(wait)
	case "limit":
		runLimit()
	case "burst":
		runBurst()
	case "restart":
		runRestart(wait)
	default:
		fmt.Println("未知 mode")
		os.Exit(1)
	}
}

// levels：18 档位里挑 4 档，各发一条；顺带说明“想要 7 秒”只能近似
func runLevels(maxWait *time.Duration) {
	picked := []int{1, 2, 3, 4} // 1s / 5s / 10s / 30s
	c, err := startConsumer(false)
	if err != nil {
		panic(err)
	}
	defer c.Shutdown()
	p, err := newProducer()
	if err != nil {
		panic(err)
	}
	if err := p.Start(); err != nil {
		panic(err)
	}
	defer p.Shutdown()

	fmt.Println("== 档位延迟：DELAY 只能落在 18 个固定值上 ==")
	var total time.Duration
	for _, lv := range picked {
		key := fmt.Sprintf("level-%02d", lv)
		now := time.Now()
		msg := primitive.NewMessage(topic, []byte(key))
		msg.WithDelayTimeLevel(lv) // 属性 DELAY=lv，broker 按 18 档表换算成投递时刻
		if _, err := p.SendSync(context.Background(), msg); err != nil {
			fmt.Printf("发送 %s 失败：%v\n", key, err)
			continue
		}
		record(key, now, now.Add(levelTable[lv]))
		if levelTable[lv] > total {
			total = levelTable[lv]
		}
	}
	// 业务要“7 秒后提醒”，档位表里没有 7s：只能选 level=2（5s）或 level=3（10s）
	// 这两条的“设定延迟”按业务的 7s 记，误差列才会显示成 -2s / +3s
	fmt.Println("业务要“7 秒后”，档位表里没有 7s：落 level=2 是 5s（早 2 秒），落 level=3 是 10s（晚 3 秒）")
	for _, lv := range []int{2, 3} {
		key := fmt.Sprintf("want7s-level%d", lv)
		now := time.Now()
		msg := primitive.NewMessage(topic, []byte(key))
		msg.WithDelayTimeLevel(lv)
		if _, err := p.SendSync(context.Background(), msg); err != nil {
			fmt.Printf("发送 %s 失败：%v\n", key, err)
			continue
		}
		record(key, now, now.Add(7*time.Second))
		if levelTable[lv] > total {
			total = levelTable[lv]
		}
	}
	if *maxWait == 0 {
		*maxWait = total + 10*time.Second
	}
	waitAll(*maxWait)
	report()
	fmt.Println("\n档位表（broker 配置 messageDelayLevel）：1s 5s 10s 30s 1m 2m 3m 4m 5m 6m 7m 8m 9m 10m 20m 30m 1h 2h")
}

// timer：不走档位，把“到期时刻”写进 TIMER_DELIVER_MS，5.3.1 的定时消息走时间轮
func runTimer(maxWait *time.Duration) {
	delays := []time.Duration{7 * time.Second, 45 * time.Second, 65 * time.Second}
	c, err := startConsumer(true)
	if err != nil {
		panic(err)
	}
	defer c.Shutdown()
	p, err := newProducer()
	if err != nil {
		panic(err)
	}
	if err := p.Start(); err != nil {
		panic(err)
	}
	defer p.Shutdown()

	fmt.Println("== 定时消息：TIMER_DELIVER_MS（任意时刻，不是档位）==")
	for _, d := range delays {
		key := fmt.Sprintf("timer-%ds", int(d.Seconds()))
		now := time.Now()
		msg := primitive.NewMessage(topic, []byte(key))
		// 值是“到期时刻的绝对毫秒”，不是“延迟多少毫秒”
		msg.WithProperty("TIMER_DELIVER_MS", strconv.FormatInt(now.Add(d).UnixMilli(), 10))
		if _, err := p.SendSync(context.Background(), msg); err != nil {
			fmt.Printf("发送 %s 失败：%v\n", key, err)
			continue
		}
		record(key, now, now.Add(d))
		fmt.Printf("  已发送 %s（到期时刻 %s）\n", key, now.Add(d).Format("15:04:05.000"))
	}
	if *maxWait == 0 {
		*maxWait = 65*time.Second + 20*time.Second
	}
	waitAll(*maxWait)
	report()
}

// limit：broker 的 timerMaxDelaySec 默认 259200（3 天），超了会怎样
func runLimit() {
	p, err := newProducer()
	if err != nil {
		panic(err)
	}
	if err := p.Start(); err != nil {
		panic(err)
	}
	defer p.Shutdown()

	fmt.Println("== 上限：timerMaxDelaySec = 259200（3 天）==")
	for _, d := range []time.Duration{72 * time.Hour, 96 * time.Hour} {
		key := fmt.Sprintf("limit-%dh", int(d.Hours()))
		now := time.Now()
		msg := primitive.NewMessage(topic, []byte(key))
		msg.WithProperty("TIMER_DELIVER_MS", strconv.FormatInt(now.Add(d).UnixMilli(), 10))
		res, err := p.SendSync(context.Background(), msg)
		if err != nil {
			fmt.Printf("  %s（%d 小时）→ 发送失败：%v\n", key, int(d.Hours()), err)
			continue
		}
		fmt.Printf("  %s（%d 小时）→ 发送成功 msgId=%s\n", key, int(d.Hours()), res.MsgID)
	}
}

// burst：200 条同一秒到期，看它们是不是“同时”被投递
func runBurst() {
	const n = 200
	due := time.Now().Add(20 * time.Second).Truncate(time.Second) // 对齐到整秒
	c, err := startConsumer(false)
	if err != nil {
		panic(err)
	}
	defer c.Shutdown()
	p, err := newProducer()
	if err != nil {
		panic(err)
	}
	if err := p.Start(); err != nil {
		panic(err)
	}
	defer p.Shutdown()

	fmt.Printf("== 尖峰：200 条消息都定在 %s 到期 ==\n", due.Format("15:04:05"))
	sentAt := time.Now()
	for i := 0; i < n; i++ {
		key := fmt.Sprintf("burst-%03d", i)
		msg := primitive.NewMessage(topic, []byte(key))
		msg.WithProperty("TIMER_DELIVER_MS", strconv.FormatInt(due.UnixMilli(), 10))
		if _, err := p.SendSync(context.Background(), msg); err != nil {
			fmt.Printf("发送 %s 失败：%v\n", key, err)
			continue
		}
		record(key, sentAt, due)
	}
	waitAll(60 * time.Second)

	mu.Lock()
	var gaps []float64
	first, last := time.Time{}, time.Time{}
	for _, p := range plans {
		if !p.got {
			continue
		}
		if first.IsZero() || p.gotAt.Before(first) {
			first = p.gotAt
		}
		if p.gotAt.After(last) {
			last = p.gotAt
		}
		gaps = append(gaps, p.gotAt.Sub(p.wantAt).Seconds())
	}
	mu.Unlock()
	sort.Float64s(gaps)
	fmt.Printf("到达 %d/%d 条：最早 %s，最晚 %s，跨度 %.2fs\n",
		len(gaps), n, first.Format("15:04:05.000"), last.Format("15:04:05.000"), last.Sub(first).Seconds())
	if len(gaps) > 0 {
		// 按 0.2 秒分桶，看投递是不是一股脑全在同一个时刻
		buckets := map[int]int{}
		for _, g := range gaps {
			buckets[int(g*5)]++
		}
		var keys []int
		for k := range buckets {
			keys = append(keys, k)
		}
		sort.Ints(keys)
		fmt.Println("到达相对“到期时刻”的分布（每桶 0.2s）：")
		for _, k := range keys {
			fmt.Printf("  %+.1fs ~ %+.1fs : %d 条\n", float64(k)/5, float64(k+1)/5, buckets[k])
		}
	}
}

// restart：发一条 75 秒后的定时消息，等人重启 broker，再看它是否仍然按时到
func runRestart(maxWait *time.Duration) {
	d := 75 * time.Second
	c, err := startConsumer(false)
	if err != nil {
		panic(err)
	}
	defer c.Shutdown()
	p, err := newProducer()
	if err != nil {
		panic(err)
	}
	if err := p.Start(); err != nil {
		panic(err)
	}
	defer p.Shutdown()

	key := "timer-restart-75s"
	now := time.Now()
	msg := primitive.NewMessage(topic, []byte(key))
	msg.WithProperty("TIMER_DELIVER_MS", strconv.FormatInt(now.Add(d).UnixMilli(), 10))
	if _, err := p.SendSync(context.Background(), msg); err != nil {
		panic(err)
	}
	record(key, now, now.Add(d))
	fmt.Printf("已发送 %s（到期时刻 %s），发送时刻 %s\n", key,
		now.Add(d).Format("15:04:05.000"), now.Format("15:04:05"))
	fmt.Println("等 15 秒后脚本会重启 broker，进程继续阻塞等消息…")
	if *maxWait == 0 {
		*maxWait = d + 150*time.Second
	}
	waitAll(*maxWait)
	report()
}
