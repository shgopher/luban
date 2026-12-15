// 原理版：不碰真实网络、不依赖 raw socket，用固定输入把 ICMP 的编码、
// 差错报文取证、TTL 逐跳、MTU 二分四件事跑一遍。go run main.go 即可。
package main

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
)

// checksum 是 RFC 1071 的 16 位反码求和；网络协议通用，不是 Go 语法。
func checksum(b []byte) uint16 {
	var sum uint32
	for i := 0; i+1 < len(b); i += 2 {
		sum += uint32(binary.BigEndian.Uint16(b[i:]))
	}
	if len(b)%2 == 1 {
		sum += uint32(b[len(b)-1]) << 8
	}
	for sum>>16 != 0 {
		sum = (sum & 0xffff) + (sum >> 16)
	}
	return ^uint16(sum)
}

func echo(kind byte, id, seq uint16, payload []byte) []byte {
	msg := make([]byte, 8+len(payload))
	msg[0] = kind
	binary.BigEndian.PutUint16(msg[4:], id)
	binary.BigEndian.PutUint16(msg[6:], seq)
	copy(msg[8:], payload)
	binary.BigEndian.PutUint16(msg[2:], checksum(msg))
	return msg
}

func main() {
	// 1) 请求：固定发送时刻 = 1765776000.123456789，序号 1。
	payload := make([]byte, 8)
	binary.BigEndian.PutUint32(payload[0:], 1765776000)
	binary.BigEndian.PutUint32(payload[4:], 123456789)
	req := echo(8, 0x1a2b, 1, payload)
	rep := echo(0, 0x1a2b, 1, payload)
	fmt.Printf("request type=%d code=%d id=%#04x seq=%d checksum=%#04x\n", req[0], req[1], 0x1a2b, 1, binary.BigEndian.Uint16(req[2:]))
	fmt.Printf("request head=% X payload=%s\n", req[:8], hex.EncodeToString(req[8:]))
	fmt.Printf("reply   head=% X\n", rep[:8])

	// 2) RTT：固定接收时刻比发送时刻晚 40.25 ms（等价于 ping 用 clock_gettime 取的两个时刻）。
	t0 := int64(binary.BigEndian.Uint32(payload[0:]))*1e9 + int64(binary.BigEndian.Uint32(payload[4:]))
	t1 := t0 + 40_250_000
	fmt.Printf("rtt=%.3f ms (t1-t0, 两个时刻都来自同一台机器)\n", float64(t1-t0)/1e6)

	// 3) 差错报文：前 8 字节 ICMP + 出错包的 IP 头 + 出错包正文前 8 字节。
	origHead := []byte{0x45, 0x00, 0x00, 0x54, 0x12, 0x34, 0x40, 0x00, 0x40, 0x06, 0x00, 0x00, 192, 0, 2, 1, 198, 51, 100, 2}
	origFirst8 := []byte{0x1f, 0x90, 0x01, 0xbb, 0x00, 0x00, 0x00, 0x01} // TCP 源端口/目的端口/序号
	errHead := echo(11, 0, 0, nil)[:8]
	fmt.Printf("error  type=%d code=%d 携带 原IP头=% X 原正文前8B=%s\n", errHead[0], 0, origHead[:4], hex.EncodeToString(origFirst8))

	// 4) TTL 逐跳：mtr 在同一路径上观测到的四跳（生产版给出真实回显）。
	for _, h := range []struct {
		ttl      int
		from     string
		typ, cod byte
	}{
		{1, "189.24.91.254", 11, 0},
		{2, "10.80.2.1", 11, 0},
		{3, "223.120.175.69", 11, 0},
		{19, "223.5.5.5", 3, 3},
	} {
		why := "TTL 耗尽"
		if h.typ == 3 {
			why = "端口不可达，判定到达终点"
		}
		fmt.Printf("ttl=%2d from=%-15s type=%d code=%d reason=%s\n", h.ttl, h.from, h.typ, h.cod, why)
	}

	// 5) MTU 二分：出口 MTU=1500（生产版实测），故最大 payload=1472。
	lo, hi := 576, 1500
	for lo < hi {
		mid := (lo + hi + 1) / 2
		fmt.Printf("probe payload=%4d total=%4d result=%s\n", mid, mid+28, map[bool]string{true: "ok", false: "DF 丢包"}[mid+28 <= 1500])
		if mid+28 <= 1500 {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	fmt.Printf("pmtu=%d payload-max=%d\n", lo+28, lo)
}
