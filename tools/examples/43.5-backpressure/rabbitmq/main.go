// 43.5 积压与背压：RabbitMQ 3.13 上的对照组。
//
// RabbitMQ 是“推模式”：队列里的消息由 broker 主动推给消费者，推多少由 prefetch 决定。
//
//	-prefetch 0（默认，等于不限）→ broker 把手里的消息全推给客户端，客户端在内存里排队
//	-prefetch 50              → broker 最多推 50 条未确认的，其余留在队列里
//
// 关键差别：RabbitMQ 的 ack 是“处理完才发”，所以无论哪种，崩溃都不丢（未 ack 会被重新投递）；
// 会出事的是内存——不限 prefetch 时，积压从 broker 搬到了消费进程的堆里。
package main

import (
	"flag"
	"fmt"
	"os"
	"runtime"
	"sync/atomic"
	"syscall"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

var (
	url       = flag.String("url", "amqp://luban:luban@127.0.0.1:5672/", "AMQP 地址")
	mode      = flag.String("mode", "", "produce|consume")
	queue     = flag.String("queue", "", "队列名")
	n         = flag.Int("n", 30000, "生产条数")
	prefetch  = flag.Int("prefetch", 50, "QoS prefetch，0 等于不限")
	procMs    = flag.Int("proc", 5, "每条处理耗时，毫秒")
	killAfter = flag.Duration("kill-after", 12*time.Second, "跑多久后 SIGKILL 自己")
)

func main() {
	flag.Parse()
	switch *mode {
	case "produce":
		produce()
	case "consume":
		consume()
	default:
		fmt.Fprintln(os.Stderr, "-mode 必填：produce|consume")
		os.Exit(2)
	}
}

func dial() (*amqp.Connection, *amqp.Channel) {
	conn, err := amqp.Dial(*url)
	if err != nil {
		panic(err)
	}
	ch, err := conn.Channel()
	if err != nil {
		panic(err)
	}
	return conn, ch
}

func heapMB() float64 {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return float64(m.HeapAlloc) / (1 << 20)
}

func produce() {
	conn, ch := dial()
	defer conn.Close()
	q, err := ch.QueueDeclare(*queue, false, false, false, false, nil)
	if err != nil {
		panic(err)
	}
	start := time.Now()
	for i := 0; i < *n; i++ {
		body := []byte(fmt.Sprintf("%d|%d", i, time.Now().UnixMilli()))
		if err := ch.Publish("", q.Name, false, false, amqp.Publishing{Body: body}); err != nil {
			panic(err)
		}
	}
	fmt.Printf("投递 %d 条到队列 %s，用时 %.1fs\n", *n, q.Name, time.Since(start).Seconds())
}

func consume() {
	conn, ch := dial()
	defer conn.Close()

	// prefetch 就是“最多允许多少条未确认的停在我这儿”
	if err := ch.Qos(*prefetch, 0, false); err != nil {
		panic(err)
	}
	deliveries, err := ch.Consume(*queue, "", false /*autoAck=false*/, false, false, false, nil)
	if err != nil {
		panic(err)
	}

	var received, acked, maxDelay int64
	start := time.Now()
	fmt.Printf("prefetch=%d（0 表示不限），每条处理 %d 毫秒，进程起始堆=%.1fMB\n", *prefetch, *procMs, heapMB())

	// 每秒打一行状态；到点就 SIGKILL 自己
	go func() {
		for t := 1; ; t++ {
			time.Sleep(time.Second)
			r, a := atomic.LoadInt64(&received), atomic.LoadInt64(&acked)
			fmt.Printf("t=%2ds 收到=%-6d 已ack=%-6d 进程内堆积=%-6d 堆=%.1fMB\n", t, r, a, r-a, heapMB())
			if time.Since(start) >= *killAfter {
				fmt.Printf("\n【崩溃前】已投递到进程=%d 已ack=%d 堆积在进程内=%d 堆=%.1fMB\n", r, a, r-a, heapMB())
				fmt.Printf("【崩溃前】已处理消息的最大端到端延迟：%d ms\n", atomic.LoadInt64(&maxDelay))
				fmt.Println(">>> SIGKILL 自己（模拟进程被硬杀，ack 一条都没补发）")
				_ = syscall.Kill(os.Getpid(), syscall.SIGKILL)
				time.Sleep(time.Second)
			}
		}
	}()

	for d := range deliveries {
		atomic.AddInt64(&received, 1)
		var seq int
		var sent int64
		fmt.Sscanf(string(d.Body), "%d|%d", &seq, &sent)
		if t := time.Now().UnixMilli() - sent; t > atomic.LoadInt64(&maxDelay) {
			atomic.StoreInt64(&maxDelay, t)
		}
		time.Sleep(time.Duration(*procMs) * time.Millisecond) // 真正的业务处理
		_ = d.Ack(false)                                      // 处理完才 ack
		atomic.AddInt64(&acked, 1)
	}
}
