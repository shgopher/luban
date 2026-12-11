// 43.8 生产版（对照账单）：同一台机器、同一条 64 字节消息、同步单条发送，
// 四个产品各自的“同步发送 TPS 与延迟”。这是本机合成基准，不是厂商峰值，不构成容量结论。
// 跑法：go run . （四个服务都按 README 起好后再跑）
package main

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/rabbitmq/amqp091-go"
	"github.com/twmb/franz-go/pkg/kgo"

	rocketmq "github.com/apache/rocketmq-client-go/v2"
	"github.com/apache/rocketmq-client-go/v2/primitive"
	"github.com/apache/rocketmq-client-go/v2/producer"
)

const n = 10000 // 每个产品发多少条

type result struct {
	name        string
	ok, fail    int
	tps         float64
	p50, p95, p99 float64 // 毫秒，同步单条往返
}

func pct(lat []float64, p float64) float64 {
	sort.Float64s(lat)
	idx := int(float64(len(lat)-1) * p)
	return lat[idx]
}

func main() {
	var results []result
	body := make([]byte, 64)
	for i := range body {
		body[i] = 'x'
	}

	// ---------- Kafka 3.7.0（acks=all，同步单条） ----------
	if r, err := benchKafka(body); err == nil {
		results = append(results, r)
	} else {
		fmt.Println("Kafka 跳过：", err)
	}

	// ---------- RocketMQ 5.3.1（SendSync） ----------
	if r, err := benchRocketMQ(body); err == nil {
		results = append(results, r)
	} else {
		fmt.Println("RocketMQ 跳过：", err)
	}

	// ---------- RabbitMQ 3.13（publisher confirm） ----------
	if r, err := benchRabbitMQ(body); err == nil {
		results = append(results, r)
	} else {
		fmt.Println("RabbitMQ 跳过：", err)
	}

	// ---------- NATS JetStream（发布即确认，落盘） ----------
	if r, err := benchNATS(body); err == nil {
		results = append(results, r)
	} else {
		fmt.Println("NATS JetStream 跳过：", err)
	}

	fmt.Printf("\n%-16s %6s %6s %8s %9s %9s %9s\n", "产品", "成功", "失败", "TPS", "p50(ms)", "p95(ms)", "p99(ms)")
	for _, r := range results {
		fmt.Printf("%-16s %6d %6d %8.0f %9.2f %9.2f %9.2f\n",
			r.name, r.ok, r.fail, r.tps, r.p50, r.p95, r.p99)
	}
	fmt.Printf("\n（%d 条 64 字节消息，同步单条发送：每发一条等这条被确认再发下一条；\n", n)
	fmt.Printf(" 本机 Apple M1 + Docker Desktop，单节点无副本，是量级参考，不是生产容量结论）\n")
}

func benchKafka(body []byte) (result, error) {
	r := result{name: "Kafka 3.7.0"}
	cl, err := kgo.NewClient(
		kgo.SeedBrokers("127.0.0.1:19093"),
		kgo.RequiredAcks(kgo.AllReplicasAcked),
		kgo.DefaultProduceTopic("bench-438"),
	)
	if err != nil {
		return r, err
	}
	defer cl.Close()
	time.Sleep(300 * time.Millisecond)

	done := make(chan struct{}, 1)
	var lat []float64
	start := time.Now()
	for i := 0; i < n; i++ {
		t1 := time.Now()
		cl.Produce(context.Background(), &kgo.Record{Value: body},
			func(_ *kgo.Record, err error) {
				if err != nil {
					r.fail++
				} else {
					r.ok++
					lat = append(lat, float64(time.Since(t1).Microseconds())/1000)
				}
				done <- struct{}{}
			})
		<-done
	}
	r.tps = float64(r.ok) / time.Since(start).Seconds()
	r.p50, r.p95, r.p99 = pct(lat, .5), pct(lat, .95), pct(lat, .99)
	return r, nil
}

func benchRocketMQ(body []byte) (result, error) {
	r := result{name: "RocketMQ 5.3.1"}
	p, err := rocketmq.NewProducer(
		producer.WithNameServer([]string{"127.0.0.1:9876"}),
		producer.WithGroupName("bench-producer-438"),
		producer.WithRetry(0),
	)
	if err != nil {
		return r, err
	}
	if err := p.Start(); err != nil {
		return r, err
	}
	defer p.Shutdown()
	time.Sleep(500 * time.Millisecond)

	var lat []float64
	start := time.Now()
	for i := 0; i < n; i++ {
		t1 := time.Now()
		res, err := p.SendSync(context.Background(), primitive.NewMessage("bench-438", body))
		if err != nil || res.Status != primitive.SendOK {
			r.fail++
		} else {
			r.ok++
			lat = append(lat, float64(time.Since(t1).Microseconds())/1000)
		}
	}
	r.tps = float64(r.ok) / time.Since(start).Seconds()
	r.p50, r.p95, r.p99 = pct(lat, .5), pct(lat, .95), pct(lat, .99)
	return r, nil
}

func benchRabbitMQ(body []byte) (result, error) {
	r := result{name: "RabbitMQ 3.13"}
	conn, err := amqp091.Dial("amqp://luban:luban@127.0.0.1:5672/")
	if err != nil {
		return r, err
	}
	defer conn.Close()
	ch, err := conn.Channel()
	if err != nil {
		return r, err
	}
	defer ch.Close()
	if _, err := ch.QueueDeclare("bench-438", true, false, false, false, nil); err != nil {
		return r, err
	}
	if err := ch.Confirm(false); err != nil {
		return r, err
	}

	var lat []float64
	start := time.Now()
	for i := 0; i < n; i++ {
		t1 := time.Now()
		conf, err := ch.PublishWithDeferredConfirm("", "bench-438", false, false,
			amqp091.Publishing{ContentType: "text/plain", Body: body})
		if err != nil {
			r.fail++
			continue
		}
		if !conf.Wait() {
			r.fail++
			continue
		}
		r.ok++
		lat = append(lat, float64(time.Since(t1).Microseconds())/1000)
	}
	r.tps = float64(r.ok) / time.Since(start).Seconds()
	r.p50, r.p95, r.p99 = pct(lat, .5), pct(lat, .95), pct(lat, .99)
	return r, nil
}

func benchNATS(body []byte) (result, error) {
	r := result{name: "NATS JetStream"}
	nc, err := nats.Connect("nats://127.0.0.1:4222")
	if err != nil {
		return r, err
	}
	defer nc.Close()
	js, err := nc.JetStream()
	if err != nil {
		return r, err
	}
	if _, err := js.AddStream(&nats.StreamConfig{Name: "BENCH-438", Subjects: []string{"bench-438-nats"}}); err != nil {
		return r, err
	}
	defer js.DeleteStream("BENCH-438")

	var lat []float64
	start := time.Now()
	for i := 0; i < n; i++ {
		t1 := time.Now()
		if _, err := js.Publish("bench-438-nats", body); err != nil {
			r.fail++
			continue
		}
		r.ok++
		lat = append(lat, float64(time.Since(t1).Microseconds())/1000)
	}
	r.tps = float64(r.ok) / time.Since(start).Seconds()
	r.p50, r.p95, r.p99 = pct(lat, .5), pct(lat, .95), pct(lat, .99)
	return r, nil
}
