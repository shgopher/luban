// 43.0 原理版：用 franz-go 直连 broker，演示 offset 的提交与续读。
// 前置：localhost:9092 有 Kafka；topic demo-offset（1 个分区）里已有 6 条消息。
package main

import (
	"context"
	"fmt"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
)

const topic = "demo-offset"

// 起一个属于消费组 go-demo 的客户端；start 只在组里还没有提交位点时生效
func newClient(start kgo.Offset) *kgo.Client {
	c, err := kgo.NewClient(
		kgo.SeedBrokers("localhost:9092"),
		kgo.ConsumerGroup("go-demo"),        // 组级位点：换一个客户端进程，位点还在
		kgo.ConsumeTopics(topic),
		kgo.ConsumeResetOffset(start),        // 组里还没有提交位点时，从哪开始读
	)
	if err != nil {
		panic(err)
	}
	return c
}

func round(name string, start kgo.Offset) {
	c := newClient(start)
	defer c.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	recs := c.PollRecords(ctx, 3) // 只取 3 条：模拟“处理到一半就退出”
	got := recs.Records()         // 展平成 []*Record
	fmt.Printf("%s：读到 %d 条\n", name, len(got))
	for _, r := range got {
		fmt.Printf("  分区%d offset=%d 值=%s\n", r.Partition, r.Offset, string(r.Value))
	}
	if len(got) == 0 {
		return
	}
	if err := c.CommitRecords(ctx, got...); err != nil { // 把“读到了哪”提交给组
		panic(err)
	}
	fmt.Printf("%s：已把最新读到的 offset 提交给消费组 go-demo\n", name)
}

func main() {
	fmt.Println("=== 第一轮：全新消费组 go-demo，从最早的消息开始读 ===")
	round("第一轮", kgo.NewOffset().AtStart())
	fmt.Println("=== 客户端退出。第二轮重启，看它从哪继续 ===")
	round("第二轮", kgo.NewOffset().AtCommitted())
}
