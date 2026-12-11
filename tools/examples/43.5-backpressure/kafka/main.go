// 43.5 积压与背压：生产版（Kafka 3.7.0）。
//
// 两条路径，输入完全一样（同一批消息、同样的处理耗时），只改两件事：
//
//	naive：拉到就提交位点，再把记录塞进进程内无界切片慢慢处理 → 崩溃即丢
//	pause：处理完才标记位点，在途超过上限就 PauseFetchTopics 停拉 → 崩溃可重放
//
// 用法见 ../run-kafka.sh。
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
)

var (
	brokers    = flag.String("brokers", "127.0.0.1:19093", "broker 地址，逗号分隔")
	mode       = flag.String("mode", "", "produce|naive|pause|drain")
	topic      = flag.String("topic", "", "主题名")
	group      = flag.String("group", "", "消费组")
	n          = flag.Int("n", 30000, "生产条数")
	rate       = flag.Int("rate", 3000, "生产速率，条/秒")
	partitions = flag.Int("partitions", 3, "生产时轮转的分区数")
	procMs     = flag.Int("proc", 5, "每条消息的处理耗时，毫秒")
	workers    = flag.Int("workers", 8, "pause 模式的 worker 数")
	inflight   = flag.Int("inflight", 500, "pause 模式的在途上限（条）")
	killAfter  = flag.Duration("kill-after", 12*time.Second, "跑多久后 SIGKILL 自己")
	maxWait    = flag.Duration("max", 60*time.Second, "drain 模式最长等待")
)

func main() {
	flag.Parse()
	bs := strings.Split(*brokers, ",")
	switch *mode {
	case "produce":
		runProduce(bs)
	case "naive":
		runNaive(bs)
	case "pause":
		runPause(bs)
	case "drain":
		runDrain(bs)
	default:
		fmt.Fprintln(os.Stderr, "-mode 必填：produce|naive|pause|drain")
		os.Exit(2)
	}
}

// 消息体就两个数：序号、发送时刻（毫秒）。消费端靠发送时刻算端到端延迟。
func encode(seq int) []byte {
	return []byte(fmt.Sprintf("%d|%d", seq, time.Now().UnixMilli()))
}

func decode(v []byte) (seq int, sentAt int64) {
	parts := strings.SplitN(string(v), "|", 2)
	seq, _ = strconv.Atoi(parts[0])
	if len(parts) == 2 {
		sentAt, _ = strconv.ParseInt(parts[1], 10, 64)
	}
	return seq, sentAt
}

func heapMB() float64 {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return float64(m.HeapAlloc) / (1 << 20)
}

// crash 用 SIGKILL 干掉自己：不跑 defer、不刷缓冲、不发离开组请求，
// 和机房掉电、OOM Kill、kubectl delete --force 一样是“没有告别”的死法。
func crash() {
	fmt.Printf("\n>>> SIGKILL 自己（模拟进程被硬杀）\n")
	_ = syscall.Kill(os.Getpid(), syscall.SIGKILL)
	time.Sleep(time.Second)
}

// lagReader 从 broker 视角读消费组积压：总 lag 和最大分区 lag。
// 这是“监控大盘上看到的那个数”，和消费进程自己数出来的“还没处理多少条”是两回事。
type lagReader struct{ adm *kadm.Client }

func newLagReader(bs []string) *lagReader {
	cl, err := kgo.NewClient(kgo.SeedBrokers(bs...))
	if err != nil {
		panic(err)
	}
	return &lagReader{adm: kadm.NewClient(cl)}
}

func (r *lagReader) read(g string) (total, max int64, ok bool) {
	res, err := r.adm.Lag(context.Background(), g)
	if err != nil {
		return 0, 0, false
	}
	dl, exists := res[g]
	if !exists {
		return 0, 0, false
	}
	for _, parts := range dl.Lag {
		for _, ml := range parts {
			if ml.Lag > 0 {
				total += ml.Lag
				if ml.Lag > max {
					max = ml.Lag
				}
			}
		}
	}
	return total, max, true
}

// ---------- 生产 ----------

func runProduce(bs []string) {
	cl, err := kgo.NewClient(
		kgo.SeedBrokers(bs...),
		kgo.DefaultProduceTopic(*topic),
		kgo.RecordPartitioner(kgo.ManualPartitioner()), // 手工轮转，保证三个分区平均
	)
	if err != nil {
		panic(err)
	}
	defer cl.Close()

	interval := time.Second / time.Duration(*rate)
	start := time.Now()
	done := make(chan struct{}, *n)
	for i := 0; i < *n; i++ {
		r := &kgo.Record{Topic: *topic, Partition: int32(i % *partitions), Value: encode(i)}
		cl.Produce(context.Background(), r, func(_ *kgo.Record, err error) {
			if err != nil {
				fmt.Println("produce err:", err)
			}
			done <- struct{}{}
		})
		if i%*rate == 0 && i > 0 {
			fmt.Printf("已发 %d 条，用时 %.1fs\n", i, time.Since(start).Seconds())
		}
		time.Sleep(interval)
	}
	for i := 0; i < *n; i++ {
		<-done
	}
	fmt.Printf("生产完成：%d 条，用时 %.1fs，平均 %.0f 条/秒\n", *n, time.Since(start).Seconds(), float64(*n)/time.Since(start).Seconds())
}

// ---------- naive：收到即提交 + 无界内存队列 ----------

func runNaive(bs []string) {
	cl, err := kgo.NewClient(
		kgo.SeedBrokers(bs...),
		kgo.ConsumerGroup(*group),
		kgo.ConsumeTopics(*topic),
		kgo.DisableAutoCommit(), // 手动提交，提交点放在“收到”那一刻
		kgo.SessionTimeout(6*time.Second),
		kgo.ClientID("naive"),
	)
	if err != nil {
		panic(err)
	}
	defer cl.Close()

	lr := newLagReader(bs)
	var (
		mu        sync.Mutex
		pending   []*kgo.Record // 无界：来多少收多少
		polled    int64
		processed int64
		maxDelay  int64
	)

	// 业务处理：一条 5ms，单线程
	go func() {
		for {
			mu.Lock()
			if len(pending) == 0 {
				mu.Unlock()
				time.Sleep(time.Millisecond)
				continue
			}
			r := pending[0]
			pending = pending[1:]
			mu.Unlock()
			_, sent := decode(r.Value)
			d := time.Now().UnixMilli() - sent
			if d > atomic.LoadInt64(&maxDelay) {
				atomic.StoreInt64(&maxDelay, d)
			}
			time.Sleep(time.Duration(*procMs) * time.Millisecond)
			atomic.AddInt64(&processed, 1)
		}
	}()

	start := time.Now()
	lastReport := start
	fmt.Printf("进程起始堆=%.1fMB\n", heapMB())
	for {
		if time.Since(start) >= *killAfter {
			total, max, ok := lr.read(*group)
			mu.Lock()
			inMem := len(pending)
			mu.Unlock()
			fmt.Printf("\n【崩溃前】broker 视角：总 lag=%d，最大分区 lag=%d（可读=%v）\n", total, max, ok)
			fmt.Printf("【崩溃前】进程内还没处理的记录：%d 条；已处理 %d 条\n", inMem, atomic.LoadInt64(&processed))
			fmt.Printf("【崩溃前】已处理消息的最大端到端延迟：%d ms\n", atomic.LoadInt64(&maxDelay))
			crash()
		}

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		fetches := cl.PollFetches(ctx)
		cancel()
		if fetches.IsClientClosed() {
			return
		}
		fetches.EachError(func(_ string, _ int32, err error) {
			if err != context.DeadlineExceeded {
				fmt.Println("fetch err:", err)
			}
		})
		var batch []*kgo.Record
		fetches.EachRecord(func(r *kgo.Record) { batch = append(batch, r) })
		if len(batch) > 0 {
			mu.Lock()
			pending = append(pending, batch...) // 无界队列
			mu.Unlock()
			atomic.AddInt64(&polled, int64(len(batch)))
			// 关键一步：记录刚收到就提交位点，处理还在后面排队
			cctx, ccancel := context.WithTimeout(context.Background(), 3*time.Second)
			cl.CommitRecords(cctx, batch...)
			ccancel()
		}

		if time.Since(lastReport) >= time.Second {
			lastReport = time.Now()
			total, max, ok := lr.read(*group)
			mu.Lock()
			inMem := len(pending)
			mu.Unlock()
			fmt.Printf("t=%2.0fs 已拉取=%-6d 已处理=%-6d 内存待处理=%-6d brokerLag=%-6d 最大分区Lag=%-6d 堆=%.1fMB 可读=%v\n",
				time.Since(start).Seconds(), atomic.LoadInt64(&polled), atomic.LoadInt64(&processed),
				inMem, total, max, heapMB(), ok)
		}
	}
}

// ---------- pause：处理完才提交 + 在途超限就停拉 ----------

func runPause(bs []string) {
	cl, err := kgo.NewClient(
		kgo.SeedBrokers(bs...),
		kgo.ConsumerGroup(*group),
		kgo.ConsumeTopics(*topic),
		// 只提交“被标记过”的位点：标记发生在处理成功之后
		kgo.AutoCommitMarks(),
		kgo.SessionTimeout(6*time.Second),
		kgo.ClientID("pause"),
	)
	if err != nil {
		panic(err)
	}
	defer cl.Close()

	lr := newLagReader(bs)
	inflightCh := make(chan *kgo.Record, *inflight) // 有界在途：这就是内存上限
	var (
		processed int64
		maxInFly  int64
		paused    int32
		pauses    int64
		maxDelay  int64
	)

	// worker 池：8 个 worker，各自处理一条 5ms
	for i := 0; i < *workers; i++ {
		go func() {
			for r := range inflightCh {
				_, sent := decode(r.Value)
				if d := time.Now().UnixMilli() - sent; d > atomic.LoadInt64(&maxDelay) {
					atomic.StoreInt64(&maxDelay, d)
				}
				time.Sleep(time.Duration(*procMs) * time.Millisecond)
				cl.MarkCommitRecords(r) // 处理成功之后才允许提交位点
				atomic.AddInt64(&processed, 1)
			}
		}()
	}

	start := time.Now()
	// 提交走单独一条线：每 500 毫秒把“已标记”的位点提交上去
	go func() {
		for {
			time.Sleep(500 * time.Millisecond)
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			err := cl.CommitMarkedOffsets(ctx)
			cancel()
			if err != nil {
				fmt.Println("提交位点失败：", err)
			}
		}
	}()

	// 报表与“到点硬杀”也走单独一条线：主循环可能正卡在停拉后的 PollFetches 里
	go func() {
		for t := 1; ; t++ {
			time.Sleep(time.Second)
			total, max, ok := lr.read(*group)
			fmt.Printf("t=%2ds 已处理=%-6d 在途=%-4d 在途峰值=%-4d brokerLag=%-6d 最大分区Lag=%-6d 堆=%.1fMB 暂停拉取=%v 可读=%v\n",
				t, atomic.LoadInt64(&processed), len(inflightCh), atomic.LoadInt64(&maxInFly),
				total, max, heapMB(), atomic.LoadInt32(&paused) == 1, ok)
			if time.Since(start) >= *killAfter {
				total, max, ok := lr.read(*group)
				fmt.Printf("\n【崩溃前】broker 视角：总 lag=%d，最大分区 lag=%d（可读=%v）\n", total, max, ok)
				fmt.Printf("【崩溃前】在途（已拉未提交）%d 条；已处理 %d 条；累计暂停拉取 %d 次\n",
					len(inflightCh), atomic.LoadInt64(&processed), atomic.LoadInt64(&pauses))
				fmt.Printf("【崩溃前】已处理消息的最大端到端延迟：%d ms\n", atomic.LoadInt64(&maxDelay))
				crash()
			}
		}
	}()

	hi, lo := *inflight*9/10, *inflight/2
	for {
		// 在途降到一半以下就恢复拉取：控制环在“停—拉”之间来回摆，平均在途就是内存上限
		if len(inflightCh) <= lo && atomic.LoadInt32(&paused) == 1 {
			cl.ResumeFetchTopics(*topic)
			atomic.StoreInt32(&paused, 0)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		fetches := cl.PollFetches(ctx)
		cancel()
		if fetches.IsClientClosed() {
			return
		}
		// 一次 fetch 里的记录是按分区分段的。这里按分区分桶再轮流投递，
		// 否则一个分区的整批会堵住队列头部，worker 再多也只在一个分区上并行。
		buckets := map[int32][]*kgo.Record{}
		fetches.EachRecord(func(r *kgo.Record) { buckets[r.Partition] = append(buckets[r.Partition], r) })
		var batch []*kgo.Record
		for more := true; more; {
			more = false
			for p := int32(0); p < int32(*partitions); p++ {
				if bs := buckets[p]; len(bs) > 0 {
					batch = append(batch, bs[0])
					buckets[p] = bs[1:]
					more = true
				}
			}
		}
		for _, r := range batch {
			if len(inflightCh) >= hi && atomic.LoadInt32(&paused) == 0 {
				cl.PauseFetchTopics(*topic) // 停拉：broker 那边继续攒着，lag 会说真话
				atomic.StoreInt32(&paused, 1)
				atomic.AddInt64(&pauses, 1)
			}
			inflightCh <- r
			if len(inflightCh) <= lo && atomic.LoadInt32(&paused) == 1 {
				cl.ResumeFetchTopics(*topic)
				atomic.StoreInt32(&paused, 0)
			}
			if l := int64(len(inflightCh)); l > atomic.LoadInt64(&maxInFly) {
				atomic.StoreInt64(&maxInFly, l)
			}
		}
	}
}

// ---------- drain：崩溃后用同一个组重放，数数还剩下多少 ----------

func runDrain(bs []string) {
	var assigned int32
	cl, err := kgo.NewClient(
		kgo.SeedBrokers(bs...),
		kgo.ConsumerGroup(*group),
		kgo.ConsumeTopics(*topic),
		kgo.AutoCommitInterval(200*time.Millisecond),
		kgo.SessionTimeout(6*time.Second),
		kgo.OnPartitionsAssigned(func(_ context.Context, _ *kgo.Client, m map[string][]int32) {
			if len(m) > 0 {
				atomic.StoreInt32(&assigned, 1)
			}
		}),
		kgo.ClientID("drain"),
	)
	if err != nil {
		panic(err)
	}
	defer cl.Close()

	lr := newLagReader(bs)

	start := time.Now()
	for atomic.LoadInt32(&assigned) == 0 {
		if time.Since(start) > 20*time.Second {
			fmt.Println("20 秒内没拿到分区，放弃")
			return
		}
		fmt.Println("等待再均衡（上一个进程被硬杀，组里还留着它的位置）……")
		time.Sleep(time.Second)
	}
	fmt.Printf("拿到分区，用时 %.0fs\n", time.Since(start).Seconds())
	var got int64
	lastGot := time.Now()
	for time.Since(start) < *maxWait {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		fetches := cl.PollFetches(ctx)
		cancel()
		if fetches.IsClientClosed() {
			break
		}
		var batch []*kgo.Record
		fetches.EachRecord(func(r *kgo.Record) { batch = append(batch, r) })
		if len(batch) == 0 {
			if time.Since(lastGot) > 2*time.Second {
				break // 连续 2 秒没有新消息，说明追平了
			}
			continue
		}
		got += int64(len(batch))
		lastGot = time.Now()
		for _, r := range batch {
			cl.MarkCommitRecords(r)
			time.Sleep(time.Duration(*procMs) * time.Millisecond)
		}
		if got%5000 < int64(len(batch)) {
			fmt.Printf("重放已处理 %d 条……\n", got)
		}
	}
	_ = cl.CommitMarkedOffsets(context.Background())
	total, max, ok := lr.read(*group)
	fmt.Printf("\n【重放结束】同一个组从已提交位点继续，实际拿到 %d 条；broker 视角 lag=%d（最大分区 %d，可读=%v）\n", got, total, max, ok)
}
