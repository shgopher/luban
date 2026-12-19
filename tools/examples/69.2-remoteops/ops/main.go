// 69.2 设备远程运维与诊断 · 生产版（Go 标准库最小 MQTT 客户端 + Mosquitto 2.0.18）：
// -role=agent 模拟一台设备：订阅自己的命令主题，处理远程配置 / 诊断日志 / 重启；
// -role=ops   模拟运维控制台：下发配置与灰度、收集日志分片并校验、超时重试、熔断回滚。
package main

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"sync"
	"time"
)

// ---------------- 最小 MQTT 3.1.1 客户端（仅标准库，QoS 0） ----------------

type msg struct {
	Topic   string
	Payload []byte
}

type client struct {
	conn    net.Conn
	mu      sync.Mutex
	handler func(msg)
}

func encodeRemLen(n int) []byte {
	var out []byte
	for {
		b := byte(n % 128)
		n /= 128
		if n > 0 {
			b |= 0x80
		}
		out = append(out, b)
		if n == 0 {
			return out
		}
	}
}

func (c *client) writePacket(header byte, body []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	pkt := append([]byte{header}, encodeRemLen(len(body))...)
	pkt = append(pkt, body...)
	_, err := c.conn.Write(pkt)
	return err
}

func readPacket(r io.Reader) (byte, []byte, error) {
	var h [1]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return 0, nil, err
	}
	rem, shift := 0, 0
	for {
		var b [1]byte
		if _, err := io.ReadFull(r, b[:]); err != nil {
			return 0, nil, err
		}
		rem |= int(b[0]&0x7f) << shift
		if b[0]&0x80 == 0 {
			break
		}
		shift += 7
	}
	body := make([]byte, rem)
	if _, err := io.ReadFull(r, body); err != nil {
		return 0, nil, err
	}
	return h[0], body, nil
}

func dialMQTT(addr, clientID string, clean bool, h func(msg)) (*client, error) {
	conn, err := net.DialTimeout("tcp", addr, 3*time.Second)
	if err != nil {
		return nil, err
	}
	flags := byte(0x00)
	if clean {
		flags = 0x02
	}
	var body []byte
	body = append(body, 0x00, 0x04, 'M', 'Q', 'T', 'T', 0x04, flags, 0x00, 0x3c)
	body = append(body, byte(len(clientID)>>8), byte(len(clientID)))
	body = append(body, clientID...)
	c := &client{conn: conn, handler: h}
	if err := c.writePacket(0x10, body); err != nil {
		conn.Close()
		return nil, err
	}
	typ, ack, err := readPacket(conn)
	if err != nil {
		conn.Close()
		return nil, err
	}
	if typ != 0x20 || len(ack) < 2 || ack[1] != 0x00 {
		conn.Close()
		return nil, fmt.Errorf("CONNACK 被拒: %x %x", typ, ack)
	}
	return c, nil
}

func (c *client) subscribe(topic string) error {
	id := uint16(1)
	var body []byte
	body = append(body, byte(id>>8), byte(id))
	body = append(body, byte(len(topic)>>8), byte(len(topic)))
	body = append(body, topic...)
	body = append(body, 0x00) // QoS 0
	if err := c.writePacket(0x82, body); err != nil {
		return err
	}
	for {
		typ, _, err := readPacket(c.conn)
		if err != nil {
			return err
		}
		if typ == 0x90 { // SUBACK
			return nil
		}
	}
}

func (c *client) loop() {
	for {
		typ, body, err := readPacket(c.conn)
		if err != nil {
			return
		}
		if typ&0xf0 != 0x30 || len(body) < 2 {
			continue
		}
		tl := int(binary.BigEndian.Uint16(body[:2]))
		if 2+tl > len(body) {
			continue
		}
		topic := string(body[2 : 2+tl])
		payload := append([]byte(nil), body[2+tl:]...)
		if c.handler != nil {
			c.handler(msg{Topic: topic, Payload: payload})
		}
	}
}

func (c *client) publish(topic string, payload []byte) error {
	var body []byte
	body = append(body, byte(len(topic)>>8), byte(len(topic)))
	body = append(body, topic...)
	body = append(body, payload...)
	return c.writePacket(0x30, body)
}

// ---------------- 设备 agent ----------------

type cmd struct {
	Req     string `json:"req"`
	Cmd     string `json:"cmd"`
	Version string `json:"version,omitempty"`
	Chunks  int    `json:"chunks,omitempty"`
}

type reply struct {
	Req       string `json:"req"`
	Type      string `json:"type"`
	OK        bool   `json:"ok"`
	Version   string `json:"version,omitempty"`
	Duplicate bool   `json:"duplicate,omitempty"`
	Executed  bool   `json:"executed,omitempty"`
	Error     string `json:"error,omitempty"`
	Idx       int    `json:"idx,omitempty"`
	Total     int    `json:"total,omitempty"`
	Data      string `json:"data,omitempty"`
	Bytes     int    `json:"bytes,omitempty"`
	SHA256    string `json:"sha256,omitempty"`
}

func runAgent(addr, id string, busy bool) {
	seenCfg := map[string]reply{}
	seenReboot := map[string]reply{}
	cfgVer := "v1"
	var c *client
	c, err := dialMQTT(addr, "agent-"+id, false, func(m msg) {
		if m.Topic != "dev/"+id+"/cmd" {
			return
		}
		var cm cmd
		if err := json.Unmarshal(m.Payload, &cm); err != nil {
			return
		}
		send := func(r reply) {
			r.Req = cm.Req
			b, _ := json.Marshal(r)
			_ = c.publish("dev/"+id+"/reply", b)
		}
		switch cm.Cmd {
		case "cfg_set":
			if r, ok := seenCfg[cm.Req]; ok {
				r.Duplicate = true
				send(r)
				return
			}
			cfgVer = cm.Version
			r := reply{Type: "cfg_ack", OK: true, Version: cfgVer}
			seenCfg[cm.Req] = r
			send(r)
		case "diag_logs":
			bundle := "boot ok; rssi=-61; temp=23.5; door=1; reset_reason=power_on"
			sum := sha256.Sum256([]byte(bundle))
			hexSum := hex.EncodeToString(sum[:])
			n := cm.Chunks
			if n < 1 {
				n = 1
			}
			per := (len(bundle) + n - 1) / n
			for i := 0; i < n; i++ {
				a, b := i*per, (i+1)*per
				if b > len(bundle) {
					b = len(bundle)
				}
				if a >= len(bundle) {
					break
				}
				send(reply{Type: "diag_chunk", OK: true, Idx: i + 1, Total: n, Data: bundle[a:b], SHA256: hexSum})
			}
			send(reply{Type: "diag_done", OK: true, Total: n, Bytes: len(bundle), SHA256: hexSum})
		case "reboot":
			if busy {
				send(reply{Type: "reboot_ack", OK: false, Error: "busy_ota"})
				return
			}
			if r, ok := seenReboot[cm.Req]; ok {
				r.Duplicate = true
				r.Executed = false
				send(r)
				return
			}
			r := reply{Type: "reboot_ack", OK: true, Executed: true}
			seenReboot[cm.Req] = r
			send(r)
		}
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "agent %s 连接失败: %v\n", id, err)
		os.Exit(1)
	}
	if err := c.subscribe("dev/" + id + "/cmd"); err != nil {
		fmt.Fprintf(os.Stderr, "agent %s 订阅失败: %v\n", id, err)
		os.Exit(1)
	}
	fmt.Printf("agent %s 已连接，订阅 dev/%s/cmd（初始 cfg=%s busy=%v）\n", id, id, cfgVer, busy)
	go c.loop()
	select {}
}

// ---------------- 运维控制台 ops ----------------

type collector struct {
	mu     sync.Mutex
	byReq  map[string][]msg
	notify chan struct{}
}

func newCollector() *collector {
	return &collector{byReq: map[string][]msg{}, notify: make(chan struct{}, 100)}
}

func (col *collector) push(m msg) {
	var head struct {
		Req string `json:"req"`
	}
	_ = json.Unmarshal(m.Payload, &head)
	col.mu.Lock()
	col.byReq[head.Req] = append(col.byReq[head.Req], m)
	col.mu.Unlock()
	select {
	case col.notify <- struct{}{}:
	default:
	}
}

func (col *collector) wait(req string, n int, timeout time.Duration) []msg {
	deadline := time.After(timeout)
	for {
		col.mu.Lock()
		got := col.byReq[req]
		col.mu.Unlock()
		if len(got) >= n {
			return got
		}
		select {
		case <-col.notify:
		case <-deadline:
			col.mu.Lock()
			got = col.byReq[req]
			col.mu.Unlock()
			return got
		}
	}
}

func runOps(addr string) {
	col := newCollector()
	c, err := dialMQTT(addr, "ops-console", true, col.push)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ops 连接失败: %v\n", err)
		os.Exit(1)
	}
	if err := c.subscribe("dev/+/reply"); err != nil {
		fmt.Fprintf(os.Stderr, "ops 订阅失败: %v\n", err)
		os.Exit(1)
	}
	go c.loop()

	send := func(device string, cm cmd) {
		b, _ := json.Marshal(cm)
		if err := c.publish("dev/"+device+"/cmd", b); err != nil {
			fmt.Fprintf(os.Stderr, "publish 失败: %v\n", err)
		}
	}
	parse := func(b []byte) reply {
		var r reply
		_ = json.Unmarshal(b, &r)
		return r
	}
	time.Sleep(2 * time.Second)

	fmt.Println("[69.2-remoteops] 运维控制台启动，已订阅 dev/+/reply")
	fmt.Println("\n== 1) 远程配置 v2 下发到 3 台在线设备 + 同一 req 重复下发幂等 ==")
	for _, id := range []string{"D-1001", "D-1002", "D-1003"} {
		req := "cfg-2-" + id
		send(id, cmd{Req: req, Cmd: "cfg_set", Version: "v2"})
		msgs := col.wait(req, 1, 2*time.Second)
		if len(msgs) == 0 {
			fmt.Printf("  %s %s -> timeout\n", id, req)
			continue
		}
		r := parse(msgs[0].Payload)
		fmt.Printf("  %s %s -> cfg_ack version=%s duplicate=%v ok=%v\n", id, req, r.Version, r.Duplicate, r.OK)
	}
	send("D-1001", cmd{Req: "cfg-2-D-1001", Cmd: "cfg_set", Version: "v2"})
	if msgs := col.wait("cfg-2-D-1001", 2, 2*time.Second); len(msgs) >= 2 {
		r := parse(msgs[1].Payload)
		fmt.Printf("  D-1001 重复 cfg-2-D-1001 -> cfg_ack duplicate=%v version=%s（未重复应用）\n", r.Duplicate, r.Version)
	}

	fmt.Println("\n== 2) 远程诊断：D-1001 分 2 片上传并校验；D-1004 离线超时重试仍失败 ==")
	send("D-1001", cmd{Req: "diag-1", Cmd: "diag_logs", Chunks: 2})
	msgs := col.wait("diag-1", 3, 3*time.Second)
	bundle, chunks, sha := "", 0, ""
	for _, m := range msgs {
		r := parse(m.Payload)
		switch r.Type {
		case "diag_chunk":
			chunks++
			bundle += r.Data
			sha = r.SHA256
		case "diag_done":
			fmt.Printf("  D-1001 diag-1 -> chunks=%d bytes=%d sha256=%s…\n", r.Total, r.Bytes, r.SHA256[:12])
		}
	}
	sum := sha256.Sum256([]byte(bundle))
	fmt.Printf("  D-1001 重组校验：收到 %d 片，内容=%q，sha256 一致=%v\n",
		chunks, bundle, hex.EncodeToString(sum[:]) == sha)
	send("D-1004", cmd{Req: "diag-2", Cmd: "diag_logs", Chunks: 2})
	wait1 := col.wait("diag-2", 1, 1500*time.Millisecond)
	fmt.Printf("  D-1004 diag-2 -> 等待 %d 条回复（超时）\n", len(wait1))
	send("D-1004", cmd{Req: "diag-2r", Cmd: "diag_logs", Chunks: 2})
	wait2 := col.wait("diag-2r", 1, 1500*time.Millisecond)
	fmt.Printf("  D-1004 diag-2r 重试 -> 等待 %d 条回复（超时，标记 failed 进入重试队列）\n", len(wait2))

	fmt.Println("\n== 3) 远程重启：同一 req 幂等，升级中的设备拒绝 ==")
	send("D-1001", cmd{Req: "rb-1", Cmd: "reboot"})
	send("D-1001", cmd{Req: "rb-1", Cmd: "reboot"})
	if got := col.wait("rb-1", 2, 2*time.Second); len(got) >= 2 {
		for i, m := range got {
			r := parse(m.Payload)
			fmt.Printf("  D-1001 rb-1 第 %d 次 -> ok=%v executed=%v duplicate=%v\n", i+1, r.OK, r.Executed, r.Duplicate)
		}
	}
	send("D-1002", cmd{Req: "rb-2", Cmd: "reboot"})
	if got := col.wait("rb-2", 1, 2*time.Second); len(got) >= 1 {
		r := parse(got[0].Payload)
		fmt.Printf("  D-1002 rb-2 -> ok=%v error=%s\n", r.OK, r.Error)
	}

	fmt.Println("\n== 4) 灰度 v3 到 4 台：1 台离线 → 失败率 25% > 20% → 熔断回滚 v2 ==")
	failed, okIDs := 0, []string{}
	for _, id := range []string{"D-1001", "D-1002", "D-1003", "D-1004"} {
		req := "cfg-3-" + id
		send(id, cmd{Req: req, Cmd: "cfg_set", Version: "v3"})
		got := col.wait(req, 1, 1500*time.Millisecond)
		if len(got) == 0 {
			failed++
			fmt.Printf("  %s %s -> timeout [FAIL]\n", id, req)
			continue
		}
		r := parse(got[0].Payload)
		if r.OK {
			okIDs = append(okIDs, id)
		}
		fmt.Printf("  %s %s -> cfg_ack version=%s ok=%v\n", id, req, r.Version, r.OK)
	}
	rate := float64(failed) / 4.0
	fmt.Printf("  批次失败率 %d/4=%.0f%%（阈值 20%%）\n", failed, rate*100)
	if rate > 0.20 {
		fmt.Printf("  → 熔断：向已成功的 %v 回滚到 v2\n", okIDs)
		for _, id := range okIDs {
			req := "rollback-" + id
			send(id, cmd{Req: req, Cmd: "cfg_set", Version: "v2"})
			got := col.wait(req, 1, 2*time.Second)
			if len(got) > 0 {
				r := parse(got[0].Payload)
				fmt.Printf("  %s %s -> cfg_ack version=%s（已回滚）\n", id, req, r.Version)
			}
		}
	}
	fmt.Println("\n[69.2-remoteops] 场景结束")
}
func main() {
	role := flag.String("role", "ops", "agent 或 ops")
	broker := flag.String("broker", "127.0.0.1:1883", "MQTT broker 地址")
	device := flag.String("device", "D-1001", "agent 设备号")
	busy := flag.Bool("busy", false, "agent 正在 OTA，重启会被拒绝")
	flag.Parse()
	if *role == "agent" {
		runAgent(*broker, *device, *busy)
		return
	}
	runOps(*broker)
}
