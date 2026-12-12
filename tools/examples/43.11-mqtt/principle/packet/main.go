package main

import (
	"bytes"
	"encoding/hex"
	"fmt"
)

// MQTT 3.1.1 的固定头只占 1 字节：高 4 位是报文类型，低 4 位是标志位。
// 类型 1 = CONNECT，3 = PUBLISH。其余类型（CONNACK 2、SUBSCRIBE 8、
// SUBACK 9、PUBACK 4、PINGREQ 12…）同样的排法，这里只实现看懂所需的最小集。
const (
	typeConnect = 1
	typePublish = 3
)

// encodeRemaining 把"剩余长度"写成变长整数：每字节 7 位有效，
// 最高位 1 表示"还有下一字节"。127 以内一字节，16383 以内两字节。
func encodeRemaining(n int) []byte {
	var out []byte
	for {
		b := byte(n % 128) // 只取低 7 位
		n /= 128
		if n > 0 {
			b |= 0x80 // 置最高位：后面还有字节
		}
		out = append(out, b)
		if n == 0 {
			return out
		}
	}
}

// decodeRemaining 反向读：遇到最高位为 0 的字节就停。返回值和消耗的字节数。
func decodeRemaining(b []byte) (int, int) {
	n, shift := 0, 0
	for i, v := range b {
		n += int(v&0x7F) << shift // 每往后一字节，权重乘 128
		if v&0x80 == 0 {
			return n, i + 1
		}
		shift += 7
	}
	return 0, 0
}

// encodeString 是 MQTT 里的"字符串"：2 字节大端长度 + UTF-8 正文。
// 主题名、客户端 ID、协议名全用这个格式，所以任何字段前面都多花 2 字节。
func encodeString(s string) []byte {
	return append([]byte{byte(len(s) >> 8), byte(len(s))}, s...)
}

// connectPacket 拼一个最简 CONNECT：协议名 + 协议级别 + 连接标志 + 心跳秒数 + 客户端 ID。
func connectPacket(clientID string, keepaliveSeconds uint16, cleanSession bool) []byte {
	var body bytes.Buffer
	body.Write(encodeString("MQTT")) // 协议名，固定 4 字节
	body.WriteByte(4)                // 协议级别：4 就是 3.1.1
	var flags byte
	if cleanSession {
		flags |= 0x02 // bit1 = clean session：断开就丢会话
	}
	body.WriteByte(flags)
	body.Write([]byte{byte(keepaliveSeconds >> 8), byte(keepaliveSeconds)})
	body.Write(encodeString(clientID))

	fixed := byte(typeConnect << 4)
	return append(append([]byte{fixed}, encodeRemaining(body.Len())...), body.Bytes()...)
}

// publishPacket 拼 PUBLISH。QoS 1 的固定头低 4 位是 0x02，正文里必须带 2 字节报文 ID。
func publishPacket(topic string, qos byte, packetID uint16, payload []byte) []byte {
	var body bytes.Buffer
	body.Write(encodeString(topic))
	if qos > 0 {
		body.Write([]byte{byte(packetID >> 8), byte(packetID)})
	}
	body.Write(payload)

	fixed := byte(typePublish<<4) | (qos << 1)
	return append(append([]byte{fixed}, encodeRemaining(body.Len())...), body.Bytes()...)
}

// parsePublish 把上面拼出来的字节再读回来，验证"编码 → 解码"闭环。
func parsePublish(pkt []byte) (topic string, qos byte, packetID uint16, payload []byte, err error) {
	if len(pkt) < 2 || pkt[0]>>4 != typePublish {
		return "", 0, 0, nil, fmt.Errorf("不是 PUBLISH 报文")
	}
	qos = (pkt[0] >> 1) & 0x03
	_, n := decodeRemaining(pkt[1:])
	body := pkt[1+n:]

	if len(body) < 2 {
		return "", 0, 0, nil, fmt.Errorf("正文太短")
	}
	tl := int(body[0])<<8 | int(body[1])
	topic = string(body[2 : 2+tl])
	body = body[2+tl:]

	if qos > 0 {
		if len(body) < 2 {
			return "", 0, 0, nil, fmt.Errorf("缺报文 ID")
		}
		packetID = uint16(body[0])<<8 | uint16(body[1])
		body = body[2:]
	}
	return topic, qos, packetID, body, nil
}

func main() {
	fmt.Println("① 剩余长度是变长整数：数越大占的字节越多，小报文只花 1 字节")
	for _, n := range []int{0, 127, 128, 16383, 16384, 2097151} {
		b := encodeRemaining(n)
		back, used := decodeRemaining(b)
		fmt.Printf("   值 %7d → %-14s（%d 字节，读回 %d，消耗 %d）\n",
			n, hex.EncodeToString(b), len(b), back, used)
	}

	conn := connectPacket("dev-1001", 60, true)
	fmt.Printf("\n② CONNECT（clientID=dev-1001, keepalive=60s, cleanSession=true）共 %d 字节\n", len(conn))
	fmt.Printf("   %s\n", hex.EncodeToString(conn))
	fmt.Printf("   固定头 %02X %02X：类型 1（CONNECT）、剩余长度 %d 字节\n", conn[0], conn[1], conn[1])

	pub := publishPacket("dev/1001/temp", 1, 7, []byte(`{"t":23.5}`))
	fmt.Printf("\n③ PUBLISH QoS1（topic=dev/1001/temp, id=7）共 %d 字节\n", len(pub))
	fmt.Printf("   %s\n", hex.EncodeToString(pub))

	topic, qos, id, payload, err := parsePublish(pub)
	fmt.Printf("   解码回来：topic=%q qos=%d id=%d payload=%s err=%v\n", topic, qos, id, payload, err)

	fmt.Println("\n④ 对拍：编 1000 条不同主题/载荷，逐条解码比对")
	bad := 0
	for i := 0; i < 1000; i++ {
		t := fmt.Sprintf("dev/%d/temp", i)
		p := []byte(fmt.Sprintf(`{"t":%d.%d}`, i%50, i%10))
		enc := publishPacket(t, byte(i%3), uint16(i%65535+1), p)
		gt, gq, gid, gp, err := parsePublish(enc)
		// QoS 0 不带报文 ID（也就没有 PUBACK 可等），这一位只能是 0
		wantID := uint16(0)
		if i%3 > 0 {
			wantID = uint16(i%65535 + 1)
		}
		if err != nil || gt != t || gq != byte(i%3) || gid != wantID || !bytes.Equal(gp, p) {
			bad++
			fmt.Printf("   不一致：i=%d err=%v got=%q/%d/%d/%s\n", i, err, gt, gq, gid, gp)
		}
	}
	fmt.Printf("   1000 条里不一致 %d 条\n", bad)
}
