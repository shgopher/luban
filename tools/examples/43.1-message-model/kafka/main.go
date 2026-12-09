// 43.1 消息模型的 Kafka 生产版演示。
//
// 四种跑法：
//
//	go run . -mode p2p     同一个消费组里两个消费者：每条消息只被投给一个消费者（点对点）
//	go run . -mode pubsub  两个消费组各一个消费者：每条消息各收到一份（发布订阅）
//	go run . -mode dup     处理完就退出、不提交位点：重启后同一批消息被重投（至少一次）
//	go run . -mode isr     acks=all + min.insync.replicas=2 但副本只有 1：生产直接报错
//
// 依赖：Kafka 4.3.2 KRaft 单节点，地址 127.0.0.1:9092。
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"sort"
	"sync"
	"time"

	"github.com/segmentio/kafka-go"
)

const brokers = "127.0.0.1:9092"

var (
	total = 30
	topic = "orders"
)

func main() {
	mode := flag.String("mode", "p2p", "p2p | pubsub | dup | isr")
	count := flag.Int("count", 30, "本批消息条数")
	tp := flag.String("topic", "orders", "topic 名；建议每次跑用新名字，避免历史数据干扰")
	gp := flag.String("group", "g-orders", "消费组前缀")
	flag.Parse()
	total = *count
	topic = *tp

	switch *mode {
	case "produce":
		produceDemoMessages()
	case "p2p":
		produceDemoMessages()
		runSameGroup(2, *gp)
	case "pubsub":
		produceDemoMessages()
		runTwoGroups(*gp)
	case "dup":
		// 第一轮和第二轮由外部脚本各跑一次，观察重复
		runNoCommit(*gp, total)
	case "isr":
		demoMinISR()
	default:
		fmt.Fprintf(os.Stderr, "未知模式 %q\n", *mode)
		os.Exit(2)
	}
}

// produceDemoMessages 写 30 条消息，key 固定，保证同一 key 落到同一分区。
func produceDemoMessages() {
	w := &kafka.Writer{
		Addr:         kafka.TCP(brokers),
		Topic:        topic,
		Balancer:     &kafka.Hash{}, // key 的哈希决定分区：同一订单永远同一分区
		RequiredAcks: kafka.RequireAll,
		BatchTimeout: 5 * time.Millisecond,
	}
	msgs := make([]kafka.Message, 0, total)
	for i := 0; i < total; i++ {
		msgs = append(msgs, kafka.Message{
			Key:   []byte(fmt.Sprintf("order-%03d", i)),
			Value: []byte(fmt.Sprintf(`{"order_id":"order-%03d","event":"paid"}`, i)),
		})
	}
	var err error
	for attempt := 0; attempt < 5; attempt++ {
		if err = w.WriteMessages(context.Background(), msgs...); err == nil {
			break
		}
		time.Sleep(500 * time.Millisecond) // 刚建好的主题，leader 元数据可能还没同步到客户端
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "生产失败：%v\n", err)
		os.Exit(1)
	}
	_ = w.Close()
	fmt.Printf("已生产 %d 条消息到 topic=%s\n\n", total, topic)
}

// runSameGroup 起 n 个同组消费者：组内竞争分区，即点对点语义。
func runSameGroup(n int, group string) {
	var (
		mu       sync.Mutex
		counts   = map[string]int{}
		parts    = map[string]map[int]bool{}
		uniq     = map[string]bool{}
		sum      int
		consumed sync.WaitGroup
	)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	for i := 0; i < n; i++ {
		name := fmt.Sprintf("consumer-%d", i+1)
		consumed.Add(1)
		go func(name string) {
			defer consumed.Done()
			r := newGroupReader(group)
			defer r.Close()
			for {
				m, err := r.ReadMessage(ctx)
				if err != nil {
					return
				}
				mu.Lock()
				counts[name]++
				sum++
				uniq[string(m.Key)] = true
				if parts[name] == nil {
					parts[name] = map[int]bool{}
				}
				parts[name][m.Partition] = true
				done := sum >= total
				mu.Unlock()
				if done {
					cancel()
					return
				}
			}
		}(name)
	}
	consumed.Wait()

	fmt.Printf("消费组 %s（%d 个消费者，同组 = 点对点）\n", group, n)
	for _, name := range sortedKeys(counts) {
		fmt.Printf("  %s 收到 %2d 条，负责分区 %v\n", name, counts[name], sortedInts(parts[name]))
	}
	fmt.Printf("  合计投递 %d 次，不同消息 %d 条，跨消费者重复 %d 条\n", sum, len(uniq), sum-len(uniq))
	fmt.Println("  → 组内每人只拿一部分，没有任何一条被投给两个消费者")
}

// runTwoGroups 起两个不同组的消费者：每个组都拿全量，即发布订阅语义。
func runTwoGroups(prefix string) {
	groups := []string{prefix + "-inventory", prefix + "-points"}
	type result struct {
		group   string
		count   int
		uniq    int
		parts   []int
		elapsed time.Duration
	}
	results := make([]result, len(groups))
	var wg sync.WaitGroup
	for i, g := range groups {
		wg.Add(1)
		go func(i int, g string) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			r := newGroupReader(g)
			defer r.Close()
			seen := map[string]bool{}
			parts := map[int]bool{}
			start := time.Now()
			count := 0
			for {
				m, err := r.ReadMessage(ctx)
				if err != nil {
					break
				}
				count++
				seen[string(m.Key)] = true
				parts[m.Partition] = true
				if count >= total {
					break
				}
			}
			results[i] = result{g, count, len(seen), ints(parts), time.Since(start)}
		}(i, g)
	}
	wg.Wait()

	fmt.Printf("两个消费组各一个消费者（不同组 = 发布订阅）\n")
	for _, r := range results {
		fmt.Printf("  组 %-12s 收到 %2d 条，唯一消息 %2d 条，覆盖分区 %v，耗时 %v\n",
			r.group, r.count, r.uniq, r.parts, r.elapsed.Round(time.Millisecond))
	}
	fmt.Printf("  → 同一批 %d 条消息，被投递了 %d 次（放大 %d 倍）\n", total, len(groups)*total, len(groups))
}

// runNoCommit 读满 n 条、打印、直接退出，不提交位点；下一轮还会从头读到同一批。
func runNoCommit(group string, n int) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r := newGroupReader(group)
	defer r.Close() // Close 不提交位点：提交只由 CommitInterval 触发的后台循环做
	seen := make([]string, 0, n)
	positions := make([]string, 0, n)
	for len(seen) < n {
		// FetchMessage 只取消息、不提交位点；ReadMessage 会在取回时顺手提交
		m, err := r.FetchMessage(ctx)
		if err != nil {
			fmt.Fprintf(os.Stderr, "读取中断：%v（本轮处理 %d 条）\n", err, len(seen))
			break
		}
		seen = append(seen, string(m.Key))
		positions = append(positions, fmt.Sprintf("p%d@%d", m.Partition, m.Offset))
	}
	sort.Strings(positions)
	fmt.Printf("本轮处理 %d 条，位置：%v\n", len(seen), positions)
	fmt.Println("进程退出，位点没有提交")
}

// demoMinISR 证明 acks=all 在 ISR 不足时不会假装成功。
func demoMinISR() {
	admin := &kafka.Client{Addr: kafka.TCP(brokers)}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// 把副本数 1 的 topic 的 min.insync.replicas 调到 2
	setMinISR := func(v string) error {
		_, err := admin.AlterConfigs(ctx, &kafka.AlterConfigsRequest{
			Resources: []kafka.AlterConfigRequestResource{{
				ResourceType: kafka.ResourceTypeTopic,
				ResourceName: topic,
				Configs: []kafka.AlterConfigRequestConfig{
					{Name: "min.insync.replicas", Value: v},
				},
			}},
		})
		return err
	}
	if err := setMinISR("2"); err != nil {
		fmt.Fprintf(os.Stderr, "修改 topic 配置失败：%v\n", err)
		os.Exit(1)
	}
	fmt.Printf("已把 topic %s 的 min.insync.replicas 改为 2（副本数仍是 1）\n", topic)

	w := &kafka.Writer{
		Addr:         kafka.TCP(brokers),
		Topic:        topic,
		Balancer:     &kafka.Hash{},
		RequiredAcks: kafka.RequireAll, // acks=all
		MaxAttempts:  1,
	}
	err := w.WriteMessages(ctx, kafka.Message{Key: []byte("order-isr"), Value: []byte(`{"probe":1}`)})
	if err != nil {
		fmt.Printf("acks=all 写入结果：失败\n  %v\n", err)
	} else {
		fmt.Println("acks=all 写入结果：成功")
	}
	_ = w.Close()

	// 改回 1，把环境恢复原样
	_ = setMinISR("1")
	fmt.Println("已恢复 min.insync.replicas=1")
}

func newGroupReader(group string) *kafka.Reader {
	return kafka.NewReader(kafka.ReaderConfig{
		Brokers:        []string{brokers},
		GroupID:        group,
		Topic:          topic,
		CommitInterval: time.Hour, // 演示需要：不让后台偷偷提交
		StartOffset:    kafka.FirstOffset,
		MaxWait:        500 * time.Millisecond,
	})
}

func sortedKeys(m map[string]int) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sortedInts(s map[int]bool) []int { return ints(s) }

func ints(s map[int]bool) []int {
	out := make([]int, 0, len(s))
	for k := range s {
		out = append(out, k)
	}
	sort.Ints(out)
	return out
}
