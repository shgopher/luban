//go:build verify

// 消费端验证：从真实 topic 拉全部消息，证明只有转正的消息对消费者可见。
package main

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/apache/rocketmq-client-go/v2"
	"github.com/apache/rocketmq-client-go/v2/consumer"
	"github.com/apache/rocketmq-client-go/v2/primitive"
)

func main() {
	var mu sync.Mutex
	var got []string
	c, err := rocketmq.NewPushConsumer(
		consumer.WithGroupName("G247_Verifier"),
		consumer.WithNameServer([]string{"127.0.0.1:19876"}),
		consumer.WithConsumeFromWhere(consumer.ConsumeFromFirstOffset),
		consumer.WithConsumerModel(consumer.Clustering),
	)
	if err != nil {
		fmt.Println("创建消费者失败：", err)
		return
	}
	c.Subscribe("T247_OrderTx", consumer.MessageSelector{}, func(ctx context.Context,
		msgs ...*primitive.MessageExt) (consumer.ConsumeResult, error) {
		mu.Lock()
		for _, m := range msgs {
			got = append(got, string(m.Body))
		}
		mu.Unlock()
		return consumer.ConsumeSuccess, nil
	})
	if err := c.Start(); err != nil {
		fmt.Println("启动消费者失败：", err)
		return
	}
	time.Sleep(5 * time.Second)
	_ = c.Shutdown()

	mu.Lock()
	defer mu.Unlock()
	fmt.Printf("消费组 G247_Verifier 从真实 topic 读到 %d 条消息：\n", len(got))
	for _, g := range got {
		fmt.Println("  VISIBLE:", g)
	}
}
