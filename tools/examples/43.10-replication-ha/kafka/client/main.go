// 复制与高可用实验用的小工具：写入（produce）与清点（consume）。
//
//	go run . produce -topic orders -n 200 -acks 1
//	go run . consume -topic orders
//
// 为什么不用 kafka-console-producer.sh：它只告诉你「命令有没有报错」，
// 而这一节要的是两个数——客户端拿到了几条 ack、宕机后还剩下几条。
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("用法: go run . produce|consume [flags]")
		os.Exit(2)
	}
	cmd := os.Args[1]
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	brokers := fs.String("brokers", "localhost:19092,localhost:19093,localhost:19094", "逗号分隔的 broker 地址")
	topic := fs.String("topic", "orders", "主题名")
	n := fs.Int("n", 200, "produce 时写多少条")
	acks := fs.String("acks", "all", "produce 时的 acks：0 / 1 / all")
	fs.Parse(os.Args[2:])

	// acks 决定「等几个副本确认」，必须在建客户端时给
	reqAcks, ok := map[string]kgo.Acks{
		"0":   kgo.NoAck(),
		"1":   kgo.LeaderAck(),
		"all": kgo.AllISRAcks(),
	}[*acks]
	if !ok {
		fmt.Println("acks 只能是 0 / 1 / all")
		os.Exit(2)
	}

	cl, err := kgo.NewClient(
		kgo.SeedBrokers(strings.Split(*brokers, ",")...),
		kgo.RequiredAcks(reqAcks),
		// 幂等写入只允许 acks=all；测 acks=1/0 时必须关掉
		kgo.DisableIdempotentWrite(),
		// 一条消息最多等 5 秒的 ack：服务端明明拒绝了，不要在这里无限重试
		kgo.RecordDeliveryTimeout(5*time.Second),
		kgo.ProducerLinger(0),
		kgo.ConsumeTopics(*topic),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
	)
	if err != nil {
		fmt.Println("建客户端失败:", err)
		os.Exit(1)
	}
	defer cl.Close()

	switch cmd {
	case "produce":
		produce(cl, *topic, *n, *acks)
	case "consume":
		consume(cl)
	default:
		fmt.Println("未知子命令:", cmd)
		os.Exit(2)
	}
}

// produce 一条一条同步写：每条都等到 ack（或失败）再写下一条。
// 慢一点没关系，这个实验要的是「哪几条真的拿到了 ack」。
func produce(cl *kgo.Client, topic string, n int, acks string) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	var okCount, failCount int
	var firstErr error
	start := time.Now()
	for i := 0; i < n; i++ {
		r := &kgo.Record{Topic: topic, Value: []byte(fmt.Sprintf("pay-%d", i))}
		if err := cl.ProduceSync(ctx, r).FirstErr(); err != nil {
			failCount++
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		okCount++
	}
	fmt.Printf("acks=%s 写入 %d 条：成功 %d，失败 %d，耗时 %s\n",
		acks, n, okCount, failCount, time.Since(start).Round(time.Millisecond))
	if firstErr != nil {
		fmt.Println("第一条错误:", firstErr)
	}
}

// consume 从最早的位置读，读到拉不出新消息为止（6 秒没有新消息就收工）。
func consume(cl *kgo.Client) {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()

	count := 0
	for {
		fetches := cl.PollFetches(ctx)
		if ctx.Err() != nil {
			break
		}
		if errs := fetches.Errors(); len(errs) > 0 {
			fmt.Println("拉取错误:", errs[0].Err)
			break
		}
		fetches.EachRecord(func(*kgo.Record) { count++ })
	}
	fmt.Printf("从最早位置读到 %d 条\n", count)
}
