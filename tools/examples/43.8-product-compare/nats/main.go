// 43.8 生产版（NATS 2.10）：Core NATS 不落盘（错过即丢）vs JetStream 落盘（可回放）
// 跑法：go run . （需要 127.0.0.1:4222 上开了 JetStream 的 nats-server，见 README）
package main

import (
	"fmt"
	"time"

	"github.com/nats-io/nats.go"
)

var t0 = time.Now()

func logf(format string, a ...any) {
	fmt.Printf("%6.2fs  %s\n", time.Since(t0).Seconds(), fmt.Sprintf(format, a...))
}

func main() {
	nc, err := nats.Connect("nats://127.0.0.1:4222")
	if err != nil {
		panic(err)
	}
	defer nc.Drain()

	// —— Part 1：Core NATS。发布时没人在线，消息直接蒸发 ——
	nc.Publish("edge-438", []byte("edge-notice-1"))
	nc.Flush()
	sub, _ := nc.SubscribeSync("edge-438")
	_, err = sub.NextMsg(2 * time.Second)
	if err != nil {
		logf("[Core] 先发后订：等了 2 秒，0 条（err=%v）——server 没有存储，发的时候没人在，就永远丢了", err)
	}

	// —— Part 2：Core NATS。先订后发能收到，但订阅一断，之后再发的也收不到 ——
	sub2, _ := nc.SubscribeSync("edge-438")
	nc.Publish("edge-438", []byte("edge-notice-2"))
	nc.Flush()
	if m, err := sub2.NextMsg(2 * time.Second); err == nil {
		logf("[Core] 先订后发：%s（在线就能收到）", m.Data)
	}
	sub2.Unsubscribe()
	nc.Publish("edge-438", []byte("edge-notice-3"))
	nc.Flush()
	sub3, _ := nc.SubscribeSync("edge-438")
	if _, err := sub3.NextMsg(2 * time.Second); err != nil {
		logf("[Core] 退订后 server 又发了一条（edge-notice-3），重新订阅：0 条——断线期间的消息补不回来")
	}

	// —— Part 3：JetStream。同样的消息落到流里，晚来的消费者也能从头读（回放）——
	js, err := nc.JetStream()
	if err != nil {
		panic(err)
	}
	_, err = js.AddStream(&nats.StreamConfig{Name: "ORDERS-438", Subjects: []string{"orders-438"}})
	if err != nil {
		panic(err)
	}
	for _, body := range []string{"order-A", "order-B"} {
		if _, err := js.Publish("orders-438", []byte(body)); err != nil {
			panic(err)
		}
	}
	logf("[JetStream] order-A、order-B 已写入流（此时还没有任何消费者）")

	sub4, err := js.SubscribeSync("orders-438", nats.DeliverAll())
	if err != nil {
		panic(err)
	}
	for i := 0; i < 2; i++ {
		m, err := sub4.NextMsg(2 * time.Second)
		if err != nil {
			panic(err)
		}
		logf("[JetStream] 事后上来的消费者读到：%s（流里存着，什么时候来都读得到）", m.Data)
	}
	if si, err := js.StreamInfo("ORDERS-438"); err == nil {
		logf("[JetStream] 流状态：Msgs=%d FirstSeq=%d LastSeq=%d", si.State.Msgs, si.State.FirstSeq, si.State.LastSeq)
	}

	// 收尾：把演示用的流删掉（可退）
	_ = js.DeleteStream("ORDERS-438")

	fmt.Printf("\n=== 小结 ===\n")
	fmt.Printf("Core NATS：不落盘。先发后订 0 条；退订期间发的 0 条\n")
	fmt.Printf("JetStream：落盘。后到的消费者把没赶上的一并读到（回放）\n")
}
