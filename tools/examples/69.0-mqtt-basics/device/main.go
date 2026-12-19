// 一台「设备」的最小 MQTT 客户端：连接时带上遗嘱，订阅命令主题，按 QoS 1 收消息。
// 用法见同目录 README；改 broker 地址用 -broker。
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

func main() {
	mode := flag.String("mode", "sub", "sub=订阅等命令，pub=发一条消息")
	broker := flag.String("broker", "tcp://127.0.0.1:1883", "broker 地址")
	id := flag.String("id", "dev-room1", "clientId，同一 broker 上必须唯一")
	topic := flag.String("topic", "home/room1/cmd", "主题")
	payload := flag.String("msg", "reboot", "pub 模式要发的消息体")
	qos := flag.Int("qos", 1, "QoS：0 / 1 / 2")
	idle := flag.Duration("idle", 6*time.Second, "sub 模式收多久")
	clean := flag.Bool("clean", false, "clean session：true 表示断开就丢弃会话与离线队列")
	flag.Parse()

	var got int
	opts := mqtt.NewClientOptions().
		AddBroker(*broker).
		SetClientID(*id).
		SetCleanSession(*clean).
		SetAutoReconnect(false). // 掉线就退出，别掩盖问题；生产里通常开 true
		SetConnectTimeout(3 * time.Second).
		SetKeepAlive(10 * time.Second)

	// 遗嘱：连接时登记，异常断开（不发 DISCONNECT）时由 broker 代发
	opts.SetWill("home/room1/status", "offline:"+*id, 1, true)

	opts.SetOnConnectHandler(func(c mqtt.Client) {
		fmt.Printf("[%s] connected, clean=%v\n", *id, *clean)
	})
	opts.SetConnectionLostHandler(func(c mqtt.Client, err error) {
		fmt.Printf("[%s] connection lost: %v\n", *id, err)
	})

	c := mqtt.NewClient(opts)
	tok := c.Connect()
	if !tok.WaitTimeout(5 * time.Second) {
		fmt.Println("connect timeout")
		os.Exit(1)
	}
	if err := tok.Error(); err != nil {
		fmt.Printf("[%s] connect failed: %v\n", *id, err) // 认证失败、端口错都在这里现形
		os.Exit(1)
	}
	defer c.Disconnect(200)

	switch *mode {
	case "pub":
		start := time.Now()
		t := c.Publish(*topic, byte(*qos), false, *payload)
		t.Wait()
		if err := t.Error(); err != nil {
			fmt.Printf("[%s] publish failed: %v\n", *id, err)
			os.Exit(1)
		}
		fmt.Printf("[%s] published %d bytes to %s qos=%d, 确认耗时 %v\n",
			*id, len(*payload), *topic, *qos, time.Since(start).Round(time.Microsecond))

	case "sub":
		// 回调可能在 Subscribe 返回前就被触发，先放进 channel，
		// 等 SUBACK 打印完再按顺序消费，保证不同重跑的输出顺序一致。
		msgs := make(chan mqtt.Message, 128)
		t := c.Subscribe(*topic, byte(*qos), func(_ mqtt.Client, m mqtt.Message) {
			msgs <- m
		})
		t.Wait()
		if err := t.Error(); err != nil {
			fmt.Printf("[%s] subscribe failed: %v\n", *id, err)
			os.Exit(1)
		}
		fmt.Printf("[%s] subscribed %s qos=%d\n", *id, *topic, *qos)
		deadline := time.After(*idle)
	loop:
		for {
			select {
			case m := <-msgs:
				got++
				fmt.Printf("[%s] recv %s = %q (qos=%d dup=%v)\n", *id, m.Topic(), m.Payload(), m.Qos(), m.Duplicate())
			case <-deadline:
				break loop
			}
		}
		fmt.Printf("[%s] 结束，共收到 %d 条\n", *id, got)
	}
}
