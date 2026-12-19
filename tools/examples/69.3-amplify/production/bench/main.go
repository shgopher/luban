// 69.3 消息侧压测客户端（paho.mqtt.golang v1.5.1）：
// 量 QoS 0 / QoS 1 发布吞吐，以及有 S 个订阅者时的 fan-out 投递吞吐。
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

func newClient(id string) mqtt.Client {
	o := mqtt.NewClientOptions().
		AddBroker("tcp://127.0.0.1:1883").
		SetClientID(id).
		SetCleanSession(true).
		SetAutoReconnect(false).
		SetConnectTimeout(5 * time.Second)
	c := mqtt.NewClient(o)
	if t := c.Connect(); t.Wait() && t.Error() != nil {
		fmt.Println("connect:", t.Error())
		os.Exit(1)
	}
	return c
}

func main() {
	mode := flag.String("mode", "q0pub", "q0pub | q1pub | fanout")
	n := flag.Int("n", 100000, "发布条数")
	subs := flag.Int("subs", 1, "fanout 的订阅者个数")
	size := flag.Int("size", 100, "每条 payload 字节数")
	flag.Parse()
	payload := []byte(strings.Repeat("x", *size))
	topic := "bench/msg"
	run := strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")

	switch *mode {
	case "q0pub", "q1pub":
		qos := byte(0)
		if *mode == "q1pub" {
			qos = 1
		}
		c := newClient("pub-" + run)
		start := time.Now()
		for i := 0; i < *n; i++ {
			if t := c.Publish(topic, qos, false, payload); t.Wait() && t.Error() != nil {
				fmt.Println("publish:", t.Error())
				os.Exit(1)
			}
		}
		d := time.Since(start)
		fmt.Printf("mode=%s n=%d size=%dB elapsed=%s rate=%.0f 条/秒\n",
			*mode, *n, *size, d.Round(time.Millisecond), float64(*n)/d.Seconds())
		c.Disconnect(100)

	case "fanout":
		var received atomic.Int64
		clients := make([]mqtt.Client, *subs)
		for i := 0; i < *subs; i++ {
			c := newClient(fmt.Sprintf("sub-%s-%d", run, i))
			clients[i] = c
			if t := c.Subscribe(topic, 0, func(mqtt.Client, mqtt.Message) { received.Add(1) }); t.Wait() && t.Error() != nil {
				fmt.Println("subscribe:", t.Error())
				os.Exit(1)
			}
		}
		time.Sleep(500 * time.Millisecond) // 等所有订阅在 broker 生效
		pub := newClient("pub-" + run)
		want := int64(*subs * *n)
		start := time.Now()
		for i := 0; i < *n; i++ {
			if t := pub.Publish(topic, 0, false, payload); t.Wait() && t.Error() != nil {
				fmt.Println("publish:", t.Error())
				os.Exit(1)
			}
		}
		for time.Since(start) < 60*time.Second && received.Load() < want {
			time.Sleep(5 * time.Millisecond)
		}
		d := time.Since(start)
		got := received.Load()
		fmt.Printf("mode=fanout subs=%d 入站=%d 投递=%d/%d elapsed=%s 投递吞吐=%.0f 条/秒\n",
			*subs, *n, got, want, d.Round(time.Millisecond), float64(got)/d.Seconds())
		pub.Disconnect(100)
		for _, c := range clients {
			c.Disconnect(100)
		}
	}
}
