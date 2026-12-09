// 43.1 消息模型的 RocketMQ 生产版演示。
//
// 三种跑法：
//
//	go run . -mode produce   往 OrderEvents 写 20 条消息（4 个队列轮转）
//	go run . -mode cluster   同一个消费组里两个消费者：队列被分走，每条只投一次（集群消费/点对点）
//	go run . -mode broadcast 同一个消费组里两个广播消费者：每条都投给两个人（广播消费/发布订阅）
//
// 依赖：RocketMQ 5.4.0 单机（nameserver 127.0.0.1:9876，broker 127.0.0.1:10911）。
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"sort"
	"sync"
	"time"

	"github.com/apache/rocketmq-client-go/v2"
	"github.com/apache/rocketmq-client-go/v2/consumer"
	"github.com/apache/rocketmq-client-go/v2/primitive"
	"github.com/apache/rocketmq-client-go/v2/producer"
)

const (
	namesrv = "127.0.0.1:9876"
	topic   = "OrderEvents"
)

type stats struct {
	mu   sync.Mutex
	keys map[string][]string // 消费者名 -> 收到的消息键
	qs   map[string]map[int]bool
}

func newStats() *stats {
	return &stats{keys: map[string][]string{}, qs: map[string]map[int]bool{}}
}

func (s *stats) add(name, key string, queueID int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.keys[name] = append(s.keys[name], key)
	if s.qs[name] == nil {
		s.qs[name] = map[int]bool{}
	}
	s.qs[name][queueID] = true
}

func (s *stats) snapshot() (map[string][]string, map[string][]int, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	keys := map[string][]string{}
	qs := map[string][]int{}
	total := 0
	for name, v := range s.keys {
		keys[name] = append([]string{}, v...)
		sort.Strings(keys[name])
		total += len(v)
	}
	for name, set := range s.qs {
		out := make([]int, 0, len(set))
		for q := range set {
			out = append(out, q)
		}
		sort.Ints(out)
		qs[name] = out
	}
	return keys, qs, total
}

func main() {
	mode := flag.String("mode", "produce", "produce | cluster | broadcast")
	group := flag.String("group", "", "消费组名；cluster/broadcast 必填，建议带时间戳避免沿用旧位点")
	n := flag.Int("n", 20, "消息条数")
	produceAfter := flag.Bool("produce-after", true, "等 rebalance 落定后再生成本批消息")
	flag.Parse()

	switch *mode {
	case "produce":
		if err := produce(*n); err != nil {
			fmt.Fprintf(os.Stderr, "生产失败：%v\n", err)
			os.Exit(1)
		}
	case "cluster":
		runConsumers(*group, consumer.Clustering, 2, *n, 26*time.Second, *produceAfter)
	case "broadcast":
		runConsumers(*group, consumer.BroadCasting, 2, *n, 6*time.Second, *produceAfter)
	default:
		fmt.Fprintf(os.Stderr, "未知模式 %q\n", *mode)
		os.Exit(2)
	}
}

func produce(n int) error {
	p, err := rocketmq.NewProducer(
		producer.WithNameServer([]string{namesrv}),
		producer.WithGroupName("PID_msgmodel"),
		producer.WithRetry(0),
	)
	if err != nil {
		return err
	}
	if err := p.Start(); err != nil {
		return err
	}
	defer func() { _ = p.Shutdown() }()

	for i := 0; i < n; i++ {
		msg := primitive.NewMessage(topic, []byte(fmt.Sprintf(`{"order_id":"order-%03d","event":"paid"}`, i)))
		msg.WithKeys([]string{fmt.Sprintf("order-%03d", i)})
		res, err := p.SendSync(context.Background(), msg)
		if err != nil {
			return fmt.Errorf("第 %d 条：%w", i, err)
		}
		fmt.Printf("  order-%03d → queue %d, offset %d\n", i, res.MessageQueue.QueueId, res.QueueOffset)
	}
	fmt.Printf("已生产 %d 条消息到 topic=%s\n\n", n, topic)
	return nil
}

// runConsumers 起两个消费者：先起 1 号，2 秒后起 2 号；等 rebalance 落定再开始收消息。
func runConsumers(group string, model consumer.MessageModel, want int, expect int, settle time.Duration, produceAfter bool) {
	if group == "" {
		fmt.Fprintln(os.Stderr, "-group 必填")
		os.Exit(2)
	}
	st := newStats()
	started := make([]rocketmq.PushConsumer, 0, want)

	for i := 0; i < want; i++ {
		name := fmt.Sprintf("consumer-%d", i+1)
		c := newConsumer(group, model, name, st)
		if err := c.Start(); err != nil {
			fmt.Fprintf(os.Stderr, "%s 启动失败：%v\n", name, err)
			os.Exit(1)
		}
		started = append(started, c)
		fmt.Printf("%s 已启动（group=%s, model=%v）\n", name, group, model)
		time.Sleep(2 * time.Second)
	}

	// 等 rebalance：集群消费的队列分配约 20s 一轮；广播不做队列分配，等订阅生效即可
	fmt.Printf("等待 rebalance / 订阅生效 …\n")
	time.Sleep(settle)
	if produceAfter {
		if err := produce(expect); err != nil {
			fmt.Fprintf(os.Stderr, "生产失败：%v\n", err)
			os.Exit(1)
		}
	}

	// 收消息：点对点组内合计收满 expect 条，广播则每个人都收满 expect 条
	end := time.Now().Add(20 * time.Second)
	for time.Now().Before(end) {
		keys, _, total := st.snapshot()
		if model == consumer.Clustering && total >= expect {
			break
		}
		if model == consumer.BroadCasting && len(keys) >= want && eachLen(keys) >= expect {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}

	keys, qs, total := st.snapshot()
	label := "集群消费（同组内分队列，点对点）"
	if model == consumer.BroadCasting {
		label = "广播消费（同组内每人一份，发布订阅）"
	}
	fmt.Printf("%s，消费组 %s\n", label, group)
	for _, name := range sortedNames(keys) {
		fmt.Printf("  %s 收到 %2d 条，队列 %v\n", name, len(keys[name]), qs[name])
	}
	fmt.Printf("  合计投递 %d 条；消息 %d 条\n", total, expect)

	for _, c := range started {
		_ = c.Shutdown()
	}
}

func eachLen(m map[string][]string) int {
	min := -1
	for _, v := range m {
		if min < 0 || len(v) < min {
			min = len(v)
		}
	}
	return min
}

func sortedNames(m map[string][]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func newConsumer(group string, model consumer.MessageModel, name string, st *stats) rocketmq.PushConsumer {
	c, err := rocketmq.NewPushConsumer(
		consumer.WithNameServer([]string{namesrv}),
		consumer.WithGroupName(group),
		consumer.WithConsumerModel(model),
		consumer.WithInstance(name),
		consumer.WithConsumeFromWhere(consumer.ConsumeFromFirstOffset),
		consumer.WithConsumerOrder(false),
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "创建消费者失败：%v\n", err)
		os.Exit(1)
	}
	err = c.Subscribe(topic, consumer.MessageSelector{},
		func(ctx context.Context, msgs ...*primitive.MessageExt) (consumer.ConsumeResult, error) {
			for _, m := range msgs {
				q := -1
				if m.Queue != nil {
					q = int(m.Queue.QueueId)
				}
				st.add(name, string(m.Body), q)
			}
			return consumer.ConsumeSuccess, nil
		})
	if err != nil {
		fmt.Fprintf(os.Stderr, "订阅失败：%v\n", err)
		os.Exit(1)
	}
	return c
}
