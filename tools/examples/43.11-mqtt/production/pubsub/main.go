package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"sort"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

// 用 Eclipse Paho 的 Go 客户端打真实 EMQX，验证三件事：
//   sub/pub 两个角色走 QoS 0/1/2；
//   clean session=false 时断线期间的 QoS1 消息会不会补发；
//   clean session=true 时同样的动作会丢多少。
//
// 全部行为由命令行开关控制，不做"预期输出"——跑出来的就是真的。

func main() {
	broker := flag.String("broker", "tcp://127.0.0.1:1883", "broker 地址")
	mode := flag.String("mode", "sub", "sub 或 pub")
	clientID := flag.String("clientid", "dev-1001", "客户端 ID（会话就是挂在它上面的）")
	topic := flag.String("topic", "dev/1001/temp", "主题")
	payload := flag.String("payload", `{"t":23.5}`, "发布内容")
	qos := flag.Int("qos", 1, "QoS：0/1/2")
	clean := flag.Bool("clean", true, "clean session：true = 断开即丢会话")
	wait := flag.Duration("wait", 8*time.Second, "sub 模式收消息的时长")
	count := flag.Int("count", 3, "pub 模式发几条")
	verbose := flag.Bool("v", false, "pub 模式逐条打印")
	seq := flag.Bool("seq", false, "pub 模式在内容后追加序号，便于看丢了哪几条")
	flag.Parse()

	opts := mqtt.NewClientOptions().
		AddBroker(*broker).
		SetClientID(*clientID).
		SetCleanSession(*clean).
		SetKeepAlive(30 * time.Second). // 30s 心跳：客户端每 30s 发一次 PINGREQ
		SetAutoReconnect(false).        // 手工控制重连，免得在会话实验里偷偷重连
		SetConnectTimeout(5 * time.Second)

	seen := make(chan string, 256)
	opts.SetDefaultPublishHandler(func(_ mqtt.Client, m mqtt.Message) {
		seen <- fmt.Sprintf("[%s] qos=%d retain=%v topic=%s payload=%s",
			time.Now().Format("15:04:05.000"), m.Qos(), m.Retained(), m.Topic(), m.Payload())
	})

	c := mqtt.NewClient(opts)
	tok := c.Connect()
	if !tok.WaitTimeout(5*time.Second) || tok.Error() != nil {
		fmt.Printf("连接失败：%v\n", tok.Error())
		os.Exit(1)
	}
	fmt.Printf("已连接 %s，clientID=%s cleanSession=%v\n", *broker, *clientID, *clean)

	switch *mode {
	case "sub":
		t := c.Subscribe(*topic, byte(*qos), nil)
		if !t.WaitTimeout(5*time.Second) || t.Error() != nil {
			fmt.Printf("订阅失败：%v\n", t.Error())
			os.Exit(1)
		}
		fmt.Printf("已订阅 %s（QoS %d），等 %v\n", *topic, *qos, *wait)

		// 收到 Ctrl-C 就正常断开（会话是否保留由 clean 决定）
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, os.Interrupt)
		deadline := time.After(*wait)
		n := 0
	loop:
		for {
			select {
			case line := <-seen:
				n++
				fmt.Println(line)
			case <-deadline:
				break loop
			case <-sig:
				break loop
			}
		}
		fmt.Printf("共收到 %d 条\n", n)

	case "pub":
		lat := make([]time.Duration, 0, *count)
		fail := 0
		for i := 0; i < *count; i++ {
			start := time.Now()
			body := *payload
			if *seq {
				body = fmt.Sprintf("%s#%d", body, i)
			}
			t := c.Publish(*topic, byte(*qos), false, body)
			if !t.WaitTimeout(5*time.Second) || t.Error() != nil {
				fail++
				if *verbose {
					fmt.Printf("第 %d 条发布失败：%v\n", i+1, t.Error())
				}
				continue
			}
			d := time.Since(start)
			lat = append(lat, d)
			// QoS1 的耗时 ≈ 等 PUBACK 的一个往返；QoS2 要等到 PUBCOMP
			if *verbose {
				fmt.Printf("第 %d 条已确认：QoS %d，耗时 %v\n", i+1, *qos, d.Round(time.Microsecond))
			}
		}
		sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
		if len(lat) > 0 {
			var sum time.Duration
			for _, d := range lat {
				sum += d
			}
			fmt.Printf("QoS %d 发出 %d 条：成功 %d 失败 %d；单条确认耗时 p50=%v p95=%v 均值=%v\n",
				*qos, *count, len(lat), fail,
				lat[len(lat)/2].Round(time.Microsecond),
				lat[len(lat)*95/100].Round(time.Microsecond),
				(sum / time.Duration(len(lat))).Round(time.Microsecond))
		}
	}

	// 断开。QoS2 在这里还要走完 PUBREL/PUBCOMP，所以给 300ms
	c.Disconnect(300)
	fmt.Println("已断开")
}
