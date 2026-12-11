// 43.8 生产版（RocketMQ 5.3.1）：半消息 + 回查、延迟级别
// 跑法：go run .（需要 127.0.0.1:9876 上的 nameserver 与一个 broker，见 README）
package main

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/apache/rocketmq-client-go/v2"
	"github.com/apache/rocketmq-client-go/v2/consumer"
	"github.com/apache/rocketmq-client-go/v2/primitive"
	"github.com/apache/rocketmq-client-go/v2/producer"
)

const (
	nsAddr   = "127.0.0.1:9876"
	txTopic  = "tx-438"
	dlyTopic = "delay-438"
)

var t0 = time.Now()

func logf(format string, a ...any) {
	fmt.Printf("%6.2fs  %s\n", time.Since(t0).Seconds(), fmt.Sprintf(format, a...))
}

// listener 是「本地事务」的那一半：broker 只管半消息，业务库改没改、改成功没有，只有生产者自己知道
type listener struct{}

// 半消息落盘成功、客户端拿到响应之后，客户端回调这里执行本地事务，并给出提交/回滚/不知道
func (listener) ExecuteLocalTransaction(m *primitive.Message) primitive.LocalTransactionState {
	switch m.GetProperty("case") {
	case "commit":
		logf("[本地事务] %s：扣款成功 → 提交半消息", m.GetKeys())
		return primitive.CommitMessageState
	case "rollback":
		logf("[本地事务] %s：库存不足 → 回滚半消息", m.GetKeys())
		return primitive.RollbackMessageState
	default:
		// 真实故障形态：本地事务其实已经提交，但回执在网络上丢了（这里直接不回话）
		logf("[本地事务] %s：提交成功，但不给 broker 回话", m.GetKeys())
		return primitive.UnknowState
	}
}

// 半消息超过 transactionTimeOut（broker 默认 6 秒）还没结论，broker 会回查生产者
func (listener) CheckLocalTransaction(m *primitive.MessageExt) primitive.LocalTransactionState {
	logf("[回查] broker 问：%s 到底成没成？→ 查库：成了 → 提交", m.GetKeys())
	return primitive.CommitMessageState
}

func main() {
	var gotTx, gotDelay int32

	// 消费者先起：它只看得见「已提交」的消息，半消息与回滚消息永远不会到它手上
	c, err := rocketmq.NewPushConsumer(
		consumer.WithNameServer([]string{nsAddr}),
		consumer.WithGroupName("tx-consumer-438"),
		consumer.WithConsumerModel(consumer.Clustering),
	)
	if err != nil {
		panic(err)
	}
	handle := func(_ context.Context, msgs ...*primitive.MessageExt) (consumer.ConsumeResult, error) {
		for _, m := range msgs {
			age := float64(time.Now().UnixMilli()-m.BornTimestamp) / 1000
			logf("[消费] %-12s 生成于第 %.2fs，收到于第 %.2fs（差 %.2fs）",
				string(m.Body), float64(m.BornTimestamp-t0.UnixMilli())/1000, float64(time.Since(t0).Seconds()), age)
			if string(m.Body) == "delay-438" {
				atomic.AddInt32(&gotDelay, 1)
			} else {
				atomic.AddInt32(&gotTx, 1)
			}
		}
		return consumer.ConsumeSuccess, nil
	}
	if err := c.Subscribe(txTopic, consumer.MessageSelector{}, handle); err != nil {
		panic(err)
	}
	if err := c.Subscribe(dlyTopic, consumer.MessageSelector{}, handle); err != nil {
		panic(err)
	}
	if err := c.Start(); err != nil {
		panic(err)
	}
	logf("消费者已启动（组 tx-consumer-438）")

	txp, err := rocketmq.NewTransactionProducer(listener{},
		producer.WithNameServer([]string{nsAddr}),
		producer.WithGroupName("tx-producer-438"),
		producer.WithRetry(0),
	)
	if err != nil {
		panic(err)
	}
	if err := txp.Start(); err != nil {
		panic(err)
	}

	for _, k := range []string{"commit", "rollback", "unknown"} {
		msg := primitive.NewMessage(txTopic, []byte("tx-"+k))
		msg.WithProperty("case", k)
		msg.WithKeys([]string{"tx-" + k})
		res, err := txp.SendMessageInTransaction(context.Background(), msg)
		if err != nil {
			logf("发送 %s 失败：%v", k, err)
			continue
		}
		logf("[发送] 半消息 tx-%-8s 状态=%v msgId=%s", k, res.State, res.MsgID)
		time.Sleep(500 * time.Millisecond)
	}

	// 普通生产者发一条延迟消息：level 2 = 5s（级别表由 broker 的 messageDelayLevel 决定）
	p, err := rocketmq.NewProducer(
		producer.WithNameServer([]string{nsAddr}),
		producer.WithGroupName("delay-producer-438"),
	)
	if err != nil {
		panic(err)
	}
	if err := p.Start(); err != nil {
		panic(err)
	}
	dmsg := primitive.NewMessage(dlyTopic, []byte("delay-438"))
	dmsg.WithDelayTimeLevel(2)
	if _, err := p.SendSync(context.Background(), dmsg); err != nil {
		logf("发送延迟消息失败：%v", err)
	}
	logf("[发送] 延迟消息 delay-438，级别 2（= 5 秒）")

	// 半消息超过 transactionTimeOut（默认 6 秒）仍未定论，broker 会按 transactionCheckInterval
	// （默认 60 秒）扫一次，再回查生产者。所以「不知道」的结论要等一分钟才会被纠正
	logf("等待回查（broker 每 60 秒扫一次过期半消息）……")
	time.Sleep(80 * time.Second)

	logf("=== 小结 ===")
	logf("事务消息收到 %d 条（应为 2：commit + 被回查救回来的 unknown；rollback 那条永远不该出现）", gotTx)
	logf("延迟消息收到 %d 条（应在发送后约 5 秒到达）", gotDelay)

	_ = p.Shutdown()
	_ = txp.Shutdown()
	_ = c.Shutdown()
}
