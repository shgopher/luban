// delayedge：实测 DELAY 属性的边界行为——0、超过 18 会怎样。
// 用全新消费组 + ConsumeFromLastOffset，只看本程序发出之后到的消息。
package main

import (
	"context"
	"fmt"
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

func main() {
	arrived := make(chan string, 16)

	c, err := rocketmq.NewPushConsumer(
		consumer.WithNameServer([]string{namesrvAddr}),
		consumer.WithGroupName("g-edge-437"),
		consumer.WithConsumeFromWhere(consumer.ConsumeFromLastOffset),
	)
	if err != nil {
		panic(err)
	}
	if err := c.Subscribe(topic, consumer.MessageSelector{},
		func(ctx context.Context, msgs ...*primitive.MessageExt) (consumer.ConsumeResult, error) {
			for _, m := range msgs {
				arrived <- fmt.Sprintf("%-10s 到达@%s DELAY=%s TIMER_DELIVER_MS=%s",
					string(m.Body), time.Now().Format("15:04:05.000"),
					m.GetProperty("DELAY"), m.GetProperty("TIMER_DELIVER_MS"))
			}
			return consumer.ConsumeSuccess, nil
		}); err != nil {
		panic(err)
	}
	if err := c.Start(); err != nil {
		panic(err)
	}
	time.Sleep(2 * time.Second) // 等消费组完成再均衡

	p, err := rocketmq.NewProducer(
		producer.WithNameServer([]string{namesrvAddr}),
		producer.WithGroupName("p-edge-437"),
		producer.WithRetry(1),
	)
	if err != nil {
		panic(err)
	}
	if err := p.Start(); err != nil {
		panic(err)
	}

	cases := []struct {
		name  string
		level int
	}{
		{"edge-dl0", 0},
		{"edge-dl19", 19},
		{"edge-dl25", 25},
	}
	for _, cs := range cases {
		msg := primitive.NewMessage(topic, []byte(cs.name))
		msg.WithDelayTimeLevel(cs.level)
		start := time.Now()
		r, err := p.SendSync(context.Background(), msg)
		if err != nil {
			fmt.Printf("%-10s 发送失败: %v\n", cs.name, err)
			continue
		}
		fmt.Printf("%-10s 发送成功 status=%v @%s\n", cs.name, r.Status, start.Format("15:04:05.000"))
	}

	// 收 30 秒：dl0 应立刻到；19/25 若「不延迟立刻投递」也会在头几秒出现，若永远不到就是被吞
	deadline := time.After(30 * time.Second)
	got := 0
	for got < 3 {
		select {
		case line := <-arrived:
			fmt.Println(line)
			got++
		case <-deadline:
			fmt.Printf("30 秒到，只到达 %d/3 条——没到的就是没被投递\n", got)
			return
		}
	}
	fmt.Println("3/3 全部到达")
}
