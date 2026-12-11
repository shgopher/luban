// 生产版：在真实 Kafka 上把顺序打坏，再看能不能救回来。
//
// 子命令（每个都对应正文里一组实验）：
//
//	skew     按 key 生产 N 条消息，制造"少数 key 吃大头"的流量
//	seq      同一个 key 连续生产 N 条带序号的消息
//	map      每个 key 生产 1 条，读回来打印 key -> 分区
//	conc     单分区消费，-workers 1 是串行，>1 是丢线程池
//	verify   按分区日志顺序读回来，打印每个 key 的序号序列
//
// 依赖：Kafka 3.7.0（KRaft 单节点，端口见 -brokers）。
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
	"sync/atomic"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
)

var (
	brokers  = flag.String("brokers", "127.0.0.1:19093", "bootstrap servers")
	mode     = flag.String("mode", "seq", "skew|seq|map|conc|verify")
	topic    = flag.String("topic", "", "topic 名")
	n        = flag.Int("n", 100, "消息条数")
	key      = flag.String("key", "order:1001", "固定 key")
	prefix   = flag.String("prefix", "k", "map 模式的 key 前缀")
	workers  = flag.Int("workers", 1, "conc 模式的并发处理数")
	hotKey   = flag.String("hotkey", "merchant:7", "skew 模式的热点 key")
	hotPct   = flag.Float64("hotpct", 0.7, "skew 模式热点 key 的占比")
	width    = flag.Int("width", 300, "skew 模式的普通 key 宽度")
	group    = flag.String("group", "g-default", "conc 模式的消费组")
	noidem   = flag.Bool("noidem", false, "关掉幂等（重试时才可能乱序）")
	inflight = flag.Int("inflight", 5, "每个 broker 的最大在途请求数")
	retries  = flag.Int("retries", 100, "生产端重试次数上限")
	start    = flag.Int("start", 1, "seq 模式的起始序号")
	gen      = flag.Int("gen", 1, "map 模式的第几轮（扩容前=1，扩容后=2）")
	batchKb  = flag.Int("batchkb", 4, "blast 模式的单批大小（KB），调小才会出现多批在途")
)

func main() {
	flag.Parse()
	if *topic == "" {
		fmt.Fprintln(os.Stderr, "必须给 -topic")
		os.Exit(2)
	}
	ctx := context.Background()

	// burst 不需要额外子命令：noidem + inflight>1 时就是"重试乱序"实验
	switch *mode {
	case "skew":
		produceSkew(ctx)
	case "seq":
		produceSeq(ctx, *n)
	case "blast":
		blastProduce(ctx, *n)
	case "map":
		produceMap(ctx)
	case "mapread":
		readMap(ctx)
	case "conc":
		consumeConcurrent(ctx)
	case "verify":
		verify(ctx)
	case "count":
		countUntilIdle(ctx)
	default:
		fmt.Fprintf(os.Stderr, "未知 mode: %s\n", *mode)
		os.Exit(2)
	}
}

func newClient(extra ...kgo.Opt) *kgo.Client {
	opts := append([]kgo.Opt{kgo.SeedBrokers(strings.Split(*brokers, ",")...)}, extra...)
	cl, err := kgo.NewClient(opts...)
	must(err)
	return cl
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "fatal:", err)
		os.Exit(1)
	}
}

// ---------------- 生产 ----------------

// skew：70% 的流量灌给一个 key，其余分给 300 个 key。
// 分区器用 franz-go 的默认实现（有 key 时是 murmur2，与 Java 客户端一致）。
func produceSkew(ctx context.Context) {
	cl := newClient()
	defer cl.Close()
	records := make([]*kgo.Record, 0, *n)
	for i := 0; i < *n; i++ {
		k := *hotKey
		if float64(i%100) >= *hotPct*100 { // 40% 以外的序号发普通 key
			k = fmt.Sprintf("merchant:%d", i%*width+1)
		}
		records = append(records, &kgo.Record{
			Topic: *topic,
			Key:   []byte(k),
			Value: []byte(fmt.Sprintf("payload-%06d-%s", i, strings.Repeat("x", 80))),
		})
	}
	res := cl.ProduceSync(ctx, records...)
	must(res.FirstErr())
	fmt.Printf("生产 %d 条（热点 key %q 占 %.0f%%，其余 %d 个 key 平摊）\n",
		*n, *hotKey, *hotPct*100, *width)
}

// seq：同一个 key，连续 N 条带序号的业务事件。
func produceSeq(ctx context.Context, count int) {
	cl := newClient(kgo.RequiredAcks(kgo.AllISRAcks()))
	defer cl.Close()
	t0 := time.Now()
	for i := 0; i < count; i++ {
		r := &kgo.Record{
			Topic: *topic,
			Key:   []byte(*key),
			Value: []byte(fmt.Sprintf("key=%s seq=%d", *key, *start+i)),
		}
		must(cl.ProduceSync(ctx, r).FirstErr())
	}
	fmt.Printf("key=%s 生产 %d 条，耗时 %s（逐条同步发送，保证写入顺序）\n",
		*key, count, time.Since(t0).Round(time.Millisecond))
}

// blast：一次把 N 条全部丢出去（不逐条等 ack），配合 broker 暂停就是"重试乱序"实验。
// 默认开幂等；-noidem 关掉幂等，-inflight 控制每个 broker 的在途批次数。
func blastProduce(ctx context.Context, count int) {
	opts := []kgo.Opt{
		kgo.MaxProduceRequestsInflightPerBroker(*inflight),
		kgo.RecordRetries(*retries),
	}
	if *noidem {
		opts = append(opts, kgo.DisableIdempotentWrite())
	}
	if *batchKb > 0 {
		opts = append(opts, kgo.ProducerBatchMaxBytes(int32(*batchKb*1024)))
	}
	cl := newClient(opts...)
	defer cl.Close()

	var ok, failed int32
	var wg sync.WaitGroup
	wg.Add(count)
	t0 := time.Now()
	for i := 0; i < count; i++ {
		r := &kgo.Record{
			Topic: *topic,
			Key:   []byte(*key),
			Value: []byte(fmt.Sprintf("key=%s seq=%d", *key, i+1)),
		}
		cl.Produce(ctx, r, func(_ *kgo.Record, err error) {
			if err != nil {
				atomic.AddInt32(&failed, 1)
			} else {
				atomic.AddInt32(&ok, 1)
			}
			wg.Done()
		})
	}
	wg.Wait()
	mode := "幂等开"
	if *noidem {
		mode = "幂等关"
	}
	fmt.Printf("一次投递 %d 条（%s，in-flight=%d），成功 %d 失败 %d，耗时 %s\n",
		count, mode, *inflight, ok, failed, time.Since(t0).Round(time.Millisecond))
}

func produceMap(ctx context.Context) {
	cl := newClient()
	defer cl.Close()
	records := make([]*kgo.Record, 0, *n)
	for i := 0; i < *n; i++ {
		k := fmt.Sprintf("%s%d", *prefix, i)
		records = append(records, &kgo.Record{
			Topic: *topic,
			Key:   []byte(k),
			Value: []byte(fmt.Sprintf("%s#%d", k, *gen)),
		})
	}
	must(cl.ProduceSync(ctx, records...).FirstErr())
	fmt.Printf("第 %d 轮：生产 %d 个 key（每个 key 1 条）\n", *gen, *n)
}

// ---------------- 消费 ----------------

// readMap：把 topic 全读一遍，按 key 排序输出 "key 分区"。
func readMap(ctx context.Context) {
	cl2, err := kgo.NewClient(
		kgo.SeedBrokers(strings.Split(*brokers, ",")...),
		kgo.ConsumeTopics(*topic),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
	)
	must(err)
	defer cl2.Close()

	kv := map[string][3]int{} // key -> [part_gen1, part_gen2, 见过的最大 gen]
	for {
		pctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		fetches := cl2.PollFetches(pctx)
		idle := pctx.Err() != nil // 超时才说明读完了；cancel 之前必须先看
		cancel()
		if idle {
			break
		}
		if errs := fetches.Errors(); len(errs) > 0 {
			must(errs[0].Err)
		}
		fetches.EachRecord(func(r *kgo.Record) {
			v := string(r.Value)
			parts := strings.Split(v, "#")
			g, _ := strconv.Atoi(parts[len(parts)-1])
			e := kv[string(r.Key)]
			if g == 1 {
				e[0] = int(r.Partition)
			} else {
				e[1] = int(r.Partition)
			}
			if g > e[2] {
				e[2] = g
			}
			kv[string(r.Key)] = e
		})
	}
	keys := make([]string, 0, len(kv))
	for k := range kv {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, _ := strconv.Atoi(strings.TrimPrefix(keys[i], *prefix))
		b, _ := strconv.Atoi(strings.TrimPrefix(keys[j], *prefix))
		return a < b
	})
	changed := 0
	for _, k := range keys {
		e := kv[k]
		fmt.Printf("%-6s 第1轮(p%d) 第2轮(p%d)\n", k, e[0], e[1])
		if e[0] != e[1] {
			changed++
		}
	}
	fmt.Printf("对比 %d 个 key：%d 个换了分区（%.0f%%），%d 个留在原分区\n",
		len(keys), changed, float64(changed)*100/float64(len(keys)), len(keys)-changed)
}

// consumeConcurrent：单分区消费。workers=1 串行处理；workers>1 把消息丢给线程池。
func consumeConcurrent(ctx context.Context) {
	cl, err := kgo.NewClient(
		kgo.SeedBrokers(strings.Split(*brokers, ",")...),
		kgo.ConsumeTopics(*topic),
		kgo.ConsumerGroup(*group), // 有组才会提交位点，便于事后看 LAG
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
	)
	must(err)
	defer cl.Close()

	type arrival struct {
		seq int
		at  time.Duration
	}
	var (
		mu       sync.Mutex
		order    []int
		start    = time.Now()
		received = 0
	)

	handle := func(seq int) {
		time.Sleep(5 * time.Millisecond) // 假装在查库、调接口
		mu.Lock()
		order = append(order, seq)
		mu.Unlock()
	}

	done := make(chan struct{})
	if *workers == 1 {
		go func() {
			for received < *n {
				fetches := cl.PollFetches(ctx)
				fetches.EachRecord(func(r *kgo.Record) {
					seq, _ := strconv.Atoi(strings.TrimPrefix(strings.Split(string(r.Value), "seq=")[1], " "))
					received++
					handle(seq)
				})
			}
			close(done)
		}()
	} else {
		jobs := make(chan int, *n)
		var wg sync.WaitGroup
		for w := 0; w < *workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for seq := range jobs {
					handle(seq)
				}
			}()
		}
		go func() {
			for received < *n {
				fetches := cl.PollFetches(ctx)
				fetches.EachRecord(func(r *kgo.Record) {
					seq, _ := strconv.Atoi(strings.TrimPrefix(strings.Split(string(r.Value), "seq=")[1], " "))
					received++
					jobs <- seq
				})
			}
			close(jobs)
			wg.Wait()
			close(done)
		}()
	}
	<-done
	elapsed := time.Since(start)

	inversions := 0
	for i := 0; i < len(order); i++ {
		for j := i + 1; j < len(order); j++ {
			if order[i] > order[j] {
				inversions++
			}
		}
	}
	show := order
	if len(show) > 12 {
		show = show[:12]
	}
	fmt.Printf("workers=%d 处理完 %d 条，耗时 %s\n", *workers, len(order), elapsed.Round(time.Millisecond))
	fmt.Printf("处理完成的前 12 个序号：%v\n", show)
	fmt.Printf("逆序对：%d（0 表示和日志顺序一致）\n", inversions)
}

// countUntilIdle：把它当成"消费到追平"，读完就退出，同时提交位点，便于看 LAG=0。
func countUntilIdle(ctx context.Context) {
	cl, err := kgo.NewClient(
		kgo.SeedBrokers(strings.Split(*brokers, ",")...),
		kgo.ConsumeTopics(*topic),
		kgo.ConsumerGroup(*group),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
		kgo.AutoCommitInterval(time.Second),
	)
	must(err)
	defer cl.Close()

	total := 0
	perPart := map[int32]int{}
	for {
		pctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		fetches := cl.PollFetches(pctx)
		idle := pctx.Err() != nil
		cancel()
		if idle {
			break
		}
		if errs := fetches.Errors(); len(errs) > 0 {
			must(errs[0].Err)
		}
		fetches.EachRecord(func(r *kgo.Record) {
			total++
			perPart[r.Partition]++
		})
	}
	parts := make([]int32, 0, len(perPart))
	for p := range perPart {
		parts = append(parts, p)
	}
	sort.Slice(parts, func(i, j int) bool { return parts[i] < parts[j] })
	for _, p := range parts {
		fmt.Printf("分区 %d 消费 %d 条\n", p, perPart[p])
	}
	fmt.Printf("消费组 %s 追平，共 %d 条\n", *group, total)
}

// verify：按分区日志顺序读回来，打印每个 key 的序号序列，用来看出"日志里"到底乱没乱。
func verify(ctx context.Context) {
	cl, err := kgo.NewClient(
		kgo.SeedBrokers(strings.Split(*brokers, ",")...),
		kgo.ConsumeTopics(*topic),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
	)
	must(err)
	defer cl.Close()

	perKey := map[string][]string{}
	perPart := map[int32]int{}
	for {
		pctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		fetches := cl.PollFetches(pctx)
		idle := pctx.Err() != nil
		cancel()
		if idle {
			break
		}
		if errs := fetches.Errors(); len(errs) > 0 {
			must(errs[0].Err)
		}
		fetches.EachRecord(func(r *kgo.Record) {
			perPart[r.Partition]++
			v := string(r.Value)
			seq := strings.TrimSpace(strings.Split(v, "seq=")[1])
			perKey[string(r.Key)] = append(perKey[string(r.Key)], fmt.Sprintf("p%d@%d seq=%s", r.Partition, r.Offset, seq))
		})
	}
	keys := make([]string, 0, len(perKey))
	for k := range perKey {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		list := perKey[k]
		nums := make([]int, 0, len(list))
		dist := map[string]int{}
		for _, item := range list {
			dist[strings.Split(item, "@")[0]]++ // item 形如 p2@17 seq=3
			f := strings.Split(item, "seq=")
			v, _ := strconv.Atoi(strings.TrimSpace(f[len(f)-1]))
			nums = append(nums, v)
		}
		inv := 0
		for i := 0; i < len(nums); i++ {
			for j := i + 1; j < len(nums); j++ {
				if nums[i] > nums[j] {
					inv++
				}
			}
		}
		show := nums
		if len(show) > 12 {
			show = show[:12]
		}
		ps := make([]string, 0, len(dist))
		for p, c := range dist {
			ps = append(ps, fmt.Sprintf("%s:%d条", p, c))
		}
		sort.Strings(ps)
		fmt.Printf("key %s 共 %d 条，分区分布 [%s]，日志顺序前 12 个序号 %v，逆序对 %d\n",
			k, len(nums), strings.Join(ps, " "), show, inv)
	}
	parts := make([]int32, 0, len(perPart))
	for p := range perPart {
		parts = append(parts, p)
	}
	sort.Slice(parts, func(i, j int) bool { return parts[i] < parts[j] })
	for _, p := range parts {
		fmt.Printf("分区 %d: %d 条\n", p, perPart[p])
	}
}
