// 43.4 生产版：Kafka 3.7.0 上的消费组、再均衡、两种协议。
//
// 一个进程就是一个消费者成员。脚本起几个进程，再杀几个，就能看见真实的
// JoinGroup / SyncGroup / Heartbeat / LeaveGroup 在客户端留下的痕迹：
//
//	ASSIGN  拿到分区（拆到具体分区号）
//	REVOKE  主动交还（正常再均衡的前半段）
//	LOST    被协调者判定为掉线后「直接丢掉」（这时分区可能已经被别人接手）
//	GAP     某个分区从上次处理到下一条之间断了多久——这就是业务看到的停顿
//
// 模式：
//
//	-mode seed     往主题里灌消息（按分区号手写，保证每个分区一样多）
//	-mode consume  加入消费组，按 -sleep 的节奏处理，结束时打汇总
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"sort"
	"sync"
	"syscall"
	"time"

	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"
)

var (
	bs       = flag.String("bs", "127.0.0.1:19093", "bootstrap")
	mode     = flag.String("mode", "consume", "seed|stream|consume")
	topic    = flag.String("topic", "", "主题")
	group    = flag.String("group", "g-434", "消费组名")
	label    = flag.String("label", "c1", "日志里的成员名字")
	balancer = flag.String("balancer", "coop", "eager=Range / coop=CooperativeSticky / both=两个都支持")
	instance = flag.String("instance", "", "静态成员 ID（group.instance.id）")
	session  = flag.Duration("session", 10*time.Second, "session.timeout.ms")
	rebal    = flag.Duration("rebalance", 10*time.Second, "rebalance.timeout.ms")
	hb       = flag.Duration("heartbeat", 1*time.Second, "heartbeat.interval.ms")
	sleep    = flag.Duration("sleep", 5*time.Millisecond, "每条消息的处理耗时")
	noauto   = flag.Bool("noauto", false, "关掉自动提交，每 -commit 条手动提交一次")
	commitOnRevoke = flag.Bool("commit-on-revoke", false, "在 OnPartitionsRevoked 里先提交位点再交还")
	commitN  = flag.Int("commit", 50, "手动提交间隔（条）")
	runFor   = flag.Duration("for", 60*time.Second, "跑多久自己退出")
	block    = flag.Duration("block", 0, "第一条消息之后卡住这么久，模拟处理卡死")
	trace    = flag.String("trace", "", "把处理过的「分区:位点」写到此文件")
	parts    = flag.Int("parts", 6, "分区数")
	n        = flag.Int("n", 300, "seed: 每个分区写多少条")
	rate     = flag.Int("rate", 20, "stream: 每个分区每秒写多少条")
)

func say(format string, a ...any) {
	fmt.Printf("%s %-4s %s\n", time.Now().Format("15:04:05.000"), "["+*label+"]", fmt.Sprintf(format, a...))
}

func fmtParts(m map[string][]int32) string {
	var out []string
	for t, ps := range m {
		sort.Slice(ps, func(i, j int) bool { return ps[i] < ps[j] })
		out = append(out, fmt.Sprintf("%s=%v", t, ps))
	}
	sort.Strings(out)
	return fmt.Sprint(out)
}

type track struct {
	mu     sync.Mutex
	count  map[int32]int
	dup    map[int32]int
	seen   map[string]struct{}
	lastAt map[int32]time.Time
	maxGap map[int32]time.Duration
	trace  *os.File
}

func newTrack(path string) *track {
	t := &track{
		count: map[int32]int{}, dup: map[int32]int{}, seen: map[string]struct{}{},
		lastAt: map[int32]time.Time{}, maxGap: map[int32]time.Duration{},
	}
	if path != "" {
		f, err := os.Create(path)
		if err != nil {
			panic(err)
		}
		t.trace = f
	}
	return t
}

func (t *track) record(r *kgo.Record) {
	now := time.Now()
	t.mu.Lock()
	defer t.mu.Unlock()
	t.count[r.Partition]++
	if last, ok := t.lastAt[r.Partition]; ok {
		if gap := now.Sub(last); gap > t.maxGap[r.Partition] {
			t.maxGap[r.Partition] = gap
		}
	}
	t.lastAt[r.Partition] = now
	key := fmt.Sprintf("%d:%s", r.Partition, r.Key)
	if _, ok := t.seen[key]; ok {
		t.dup[r.Partition]++
	}
	t.seen[key] = struct{}{}
	if t.trace != nil {
		fmt.Fprintf(t.trace, "p%d:%08d:%d\n", r.Partition, r.Offset, now.UnixMilli())
	}
}

func (t *track) summary() {
	t.mu.Lock()
	defer t.mu.Unlock()
	total, dups := 0, 0
	var ps []int32
	for p := range t.count {
		ps = append(ps, p)
	}
	sort.Slice(ps, func(i, j int) bool { return ps[i] < ps[j] })
	for _, p := range ps {
		total += t.count[p]
		dups += t.dup[p]
	}
	say("汇总：处理 %d 条，其中进程内重复 %d 条", total, dups)
	for _, p := range ps {
		say("  p%-2d 处理 %-5d 重复 %-3d 最长空档 %v", p, t.count[p], t.dup[p], t.maxGap[p].Round(10*time.Millisecond))
	}
	if t.trace != nil {
		t.trace.Close()
	}
}

func main() {
	flag.Parse()
	if *mode == "seed" {
		seed()
		return
	}
	if *mode == "stream" {
		stream()
		return
	}
	if *mode == "group" {
		describeGroup()
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	tr := newTrack(*trace)
	opts := []kgo.Opt{
		kgo.SeedBrokers(*bs),
		kgo.ConsumerGroup(*group),
		kgo.ConsumeTopics(*topic),
		kgo.ClientID(*label),
		kgo.SessionTimeout(*session),
		kgo.HeartbeatInterval(*hb),
		kgo.RebalanceTimeout(*rebal),
		kgo.OnPartitionsAssigned(func(_ context.Context, _ *kgo.Client, m map[string][]int32) {
			say("ASSIGN %s", fmtParts(m))
		}),
		kgo.OnPartitionsRevoked(func(ctx context.Context, cl *kgo.Client, m map[string][]int32) {
			// 交还之前先把位点落下去：franz-go 自定义了这个回调之后，
			// 它不会替你提交，位点就停在上一批——重启后从这里重放。
			if *commitOnRevoke {
				t0 := time.Now()
				if err := cl.CommitUncommittedOffsets(ctx); err != nil {
					say("撤销时提交失败：%v", err)
				} else {
					say("REVOKE %s（交还前已提交位点，%v）", fmtParts(m), time.Since(t0).Round(time.Millisecond))
					return
				}
			}
			say("REVOKE %s", fmtParts(m))
		}),
		kgo.OnPartitionsLost(func(_ context.Context, _ *kgo.Client, m map[string][]int32) {
			say("LOST   %s（这些分区可能已被别人接手）", fmtParts(m))
		}),
	}
	switch *balancer {
	case "coop":
		opts = append(opts, kgo.Balancers(kgo.CooperativeStickyBalancer()))
	case "both": // 两套都报上去：组内协商，迁移的中间态就靠它
		opts = append(opts, kgo.Balancers(kgo.RangeBalancer(), kgo.CooperativeStickyBalancer()))
	default:
		opts = append(opts, kgo.Balancers(kgo.RangeBalancer()))
	}
	if *instance != "" {
		opts = append(opts, kgo.InstanceID(*instance))
	}
	if *noauto {
		opts = append(opts, kgo.DisableAutoCommit())
	}

	cl, err := kgo.NewClient(opts...)
	if err != nil {
		say("建客户端失败：%v", err)
		os.Exit(1)
	}
	defer cl.Close()

	say("加入组 %s（协议 %s，静态成员=%q）", *group, *balancer, *instance)
	done := time.After(*runFor)
	processed, blocked := 0, false
	var pending []*kgo.Record

	for {
		select {
		case <-ctx.Done():
			goto out
		case <-done:
			goto out
		default:
		}

		fetches := cl.PollFetches(ctx)
		if ctx.Err() != nil {
			goto out
		}
		if errs := fetches.Errors(); len(errs) > 0 {
			for _, e := range errs {
				say("拉取错误：%v", e)
			}
		}
		var last *kgo.Record
		fetches.EachRecord(func(r *kgo.Record) {
			tr.record(r)
			last = r
			processed++
			if *sleep > 0 {
				time.Sleep(*sleep)
			}
			if *block > 0 && !blocked {
				blocked = true
				say("处理卡住 %v（模拟一批消息处理不完）", *block)
				time.Sleep(*block)
			}
		})
		if last != nil {
			pending = append(pending, last)
			if *noauto && len(pending) >= *commitN {
				if err := cl.CommitRecords(ctx, pending...); err != nil {
					say("提交失败：%v", err)
				}
				pending = pending[:0]
			}
		}
	}

out:
	say("退出（共处理 %d 条）", processed)
	tr.summary()
}

// describeGroup 用 DescribeGroups 把「状态、协议、成员」打出来：
// 状态是 Stable 还是 PreparingRebalance、协议名是 range 还是 cooperative-sticky、
// 成员带不带 instanceID——这三样都是再均衡行为最直接的外部证据。
func describeGroup() {
	ctx := context.Background()
	cl, err := kgo.NewClient(kgo.SeedBrokers(*bs))
	if err != nil {
		panic(err)
	}
	defer cl.Close()

	req := kmsg.NewPtrDescribeGroupsRequest()
	req.Groups = []string{*group}
	resp, err := req.RequestWith(ctx, cl)
	if err != nil {
		panic(err)
	}
	for _, g := range resp.Groups {
		if g.ErrorCode != 0 {
			fmt.Printf("组 %s 查询失败：%v\n", g.Group, kerr.ErrorForCode(g.ErrorCode))
			continue
		}
		fmt.Printf("组 %s  状态=%s  协议=%s/%s  成员数=%d\n",
			g.Group, g.State, g.ProtocolType, g.Protocol, len(g.Members))
		for _, m := range g.Members {
			inst := "-"
			if m.InstanceID != nil && *m.InstanceID != "" {
				inst = *m.InstanceID
			}
			fmt.Printf("  成员 clientID=%-4s instanceID=%-4s memberID=%s\n", m.ClientID, inst, m.MemberID)
		}
	}
}

// stream 持续按固定速率往每个分区写消息：消费者始终有活干，
// 于是“某个分区断了几秒”才是真的断了，而不是被别的分区排队堵住。
func stream() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cl, err := kgo.NewClient(
		kgo.SeedBrokers(*bs),
		kgo.DefaultProduceTopic(*topic),
		kgo.RecordPartitioner(kgo.ManualPartitioner()),
	)
	if err != nil {
		panic(err)
	}
	defer cl.Close()

	iv := time.Second / time.Duration(*rate**parts)
	tk := time.NewTicker(iv)
	defer tk.Stop()
	deadline := time.After(*runFor)
	seq := make([]int, *parts)
	i := 0
	fmt.Printf("开始写入：每个分区 %d 条/秒（每 %v 一条），持续 %v\n", *rate, iv.Round(time.Millisecond), *runFor)

	for {
		select {
		case <-ctx.Done():
			goto done
		case <-deadline:
			goto done
		case <-tk.C:
			p := i % *parts
			r := &kgo.Record{
				Topic: *topic, Partition: int32(p),
				Key:   []byte(fmt.Sprintf("p%d-%05d", p, seq[p])),
				Value: []byte(fmt.Sprintf(`{"p":%d,"seq":%d}`, p, seq[p])),
			}
			cl.Produce(ctx, r, nil) // 异步写，丢一条不影响这个实验
			seq[p]++
			i++
		}
	}
done:
	cl.Flush(context.Background())
	fmt.Printf("写入结束：共 %d 条\n", i)
}

// seed 按分区号手动写消息：每个分区一样多，方便数「谁处理了哪些」。
func seed() {
	ctx := context.Background()
	cl, err := kgo.NewClient(
		kgo.SeedBrokers(*bs),
		kgo.DefaultProduceTopic(*topic),
		kgo.RecordPartitioner(kgo.ManualPartitioner()),
	)
	if err != nil {
		panic(err)
	}
	defer cl.Close()
	for i := 0; i < *n; i++ {
		for p := 0; p < *parts; p++ {
			r := &kgo.Record{
				Topic: *topic, Partition: int32(p),
				Key:   []byte(fmt.Sprintf("p%d-%04d", p, i)),
				Value: []byte(fmt.Sprintf(`{"p":%d,"seq":%d}`, p, i)),
			}
			if err := cl.ProduceSync(ctx, r).FirstErr(); err != nil {
				panic(err)
			}
		}
	}
	fmt.Printf("已写入 %d 个分区 × %d 条 = %d 条到 %s\n", *parts, *n, *parts**n, *topic)
}
