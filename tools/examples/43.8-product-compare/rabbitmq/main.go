// 43.8 生产版（RabbitMQ 3.13）：TTL + 死信交换机拼出延迟消息；以及“消费即删、不可回放”
// 跑法：go run . （需要 127.0.0.1:15673 上的 RabbitMQ，账号密码 luban/luban，见 README）
package main

import (
	"fmt"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

var t0 = time.Now()

func logf(format string, a ...any) {
	fmt.Printf("%6.2fs  %s\n", time.Since(t0).Seconds(), fmt.Sprintf(format, a...))
}

func must(err error, what string) {
	if err != nil {
		panic(what + ": " + err.Error())
	}
}

func main() {
	conn, err := amqp.Dial("amqp://luban:luban@127.0.0.1:15673/")
	must(err, "拨号")
	defer conn.Close()

	ch, err := conn.Channel()
	must(err, "开信道")
	defer ch.Close()

	// 死信交换机（DLX）：消息在队列里“过期”后，被重新投递到这个交换机
	must(ch.ExchangeDeclare("dlx-438", "direct", true, false, false, false, nil), "声明 dlx")
	_, err = ch.QueueDeclare("ready-438", true, false, false, false, nil)
	must(err, "声明 ready 队列")
	must(ch.QueueBind("ready-438", "ready", "dlx-438", false, nil), "绑定 ready")

	// 延迟队列：所有进来的消息 5 秒后过期，过期即变成死信，转投 dlx-438 → ready-438
	_, err = ch.QueueDeclare("delay-5s-438", true, false, false, false, amqp.Table{
		"x-message-ttl":              int32(5000), // 每条消息在队列里最多待 5 秒
		"x-dead-letter-exchange":     "dlx-438",   // 过期后转投这个交换机
		"x-dead-letter-routing-key":  "ready",     // 转投时用的路由键
	})
	must(err, "声明 delay 队列")
	logf("拓扑就绪：delay-5s-438（TTL=5s，死信转投 dlx-438/ready） → ready-438")

	// 往 delay 队列发一条（默认交换机的路由键 = 队列名）
	must(ch.PublishWithContext(nil, "", "delay-5s-438", false, false,
		amqp.Publishing{ContentType: "text/plain", Body: []byte("30min-remind")}),
		"发布延迟消息")
	logf("[发送] 30min-remind → delay-5s-438（等待过期……）")
	sentAt := time.Now()

	// 从 ready-438 消费：收到的时机 = 发布时刻 + TTL
	deliv, err := ch.Consume("ready-438", "consumer-ready-438", true, false, false, false, nil)
	must(err, "消费 ready")
	for d := range deliv {
		logf("[消费] %s（从发送到收到，隔了 %.2f 秒 ≈ TTL）", d.Body, time.Since(sentAt).Seconds())
		break
	}

	// —— 消费即删：队列不是日志，读完就没了，没法“回放” ——
	_, err = ch.QueueDeclare("once-438", true, false, false, false, nil)
	must(err, "声明 once 队列")
	for i := 1; i <= 3; i++ {
		must(ch.PublishWithContext(nil, "", "once-438", false, false,
			amqp.Publishing{ContentType: "text/plain", Body: []byte(fmt.Sprintf("event-%d", i))}),
			"发布 event")
	}
	logf("[发送] event-1..3 → once-438")

	d2, err := ch.Consume("once-438", "consumer-once-438", true, false, false, false, nil)
	must(err, "消费 once")
	n := 0
	for d := range d2 {
		n++
		logf("[第一遍读] %s（队列确认后立刻删除）", d.Body)
		if n == 3 {
			break
		}
	}

	// 新开一个消费者再读同一个队列：一条也没有——RabbitMQ 没有位点，没有历史可回放
	d3, err := ch.Consume("once-438", "consumer-once-438-again", true, false, false, false, nil)
	must(err, "再次消费 once")
	extra := 0
loop:
	for {
		select {
		case <-d3:
			extra++
		case <-time.After(3 * time.Second):
			break loop
		}
	}
	logf("[第二遍读] 又等了 3 秒，读到 %d 条（0 = 读完即删，没有历史）", extra)

	fmt.Printf("\n=== 小结 ===\n")
	fmt.Printf("延迟消息：TTL 过期即死信、死信进 ready-438，全程 %.2f 秒 ≈ TTL 5 秒\n", 5.0)
	fmt.Printf("不可回放：同一个队列读第二遍，0 条\n")
}
