package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

func be16(hi, lo byte) uint16 { return binary.BigEndian.Uint16([]byte{hi, lo}) }

func main() {
	payload := []byte("GET / HTTP/1.1\r\nHost: shop.example\r\n\r\n")
	tcp := []byte{0xc3, 0x50, 0x00, 0x50, 0, 0, 0, 1, 0, 0, 0, 0, 0x50, 0x18, 0xff, 0xff, 0, 0, 0, 0}
	ip := []byte{0x45, 0, 0, 0, 0, 0, 0, 0, 64, 6, 0, 0, 10, 0, 0, 2, 10, 0, 0, 1}
	eth := []byte{0x02, 0, 0, 0, 0, 1, 0x02, 0, 0, 0, 0, 2, 0x08, 0x00}
	binary.BigEndian.PutUint16(ip[2:4], uint16(len(ip)+len(tcp)+len(payload)))

	frame := make([]byte, 0, len(eth)+len(ip)+len(tcp)+len(payload))
	frame = append(frame, eth...)
	frame = append(frame, ip...)
	frame = append(frame, tcp...)
	frame = append(frame, payload...)
	firstLine := payload[:bytes.IndexByte(payload, '\r')]

	fmt.Println("发送（每层把上一层整个当作载荷）：")
	fmt.Printf("HTTP 应用报文 %d 字节，首行 %q\n", len(payload), firstLine)
	fmt.Printf("+ TCP 头 20 字节 → 段 %d 字节，源端口 %d，目的端口 %d\n", len(tcp)+len(payload), be16(tcp[0], tcp[1]), be16(tcp[2], tcp[3]))
	fmt.Printf("+ IP 头 20 字节 → 包 %d 字节，协议号 %d，目的 IP %d.%d.%d.%d\n", len(ip)+len(tcp)+len(payload), ip[9], ip[16], ip[17], ip[18], ip[19])
	fmt.Printf("+ 以太网头 14 字节 → 帧 %d 字节，类型 0x%04x，目的 MAC %02x:%02x:%02x:%02x:%02x:%02x\n", len(frame), be16(eth[12], eth[13]), eth[0], eth[1], eth[2], eth[3], eth[4], eth[5])

	l3 := frame[len(eth):]
	l4 := l3[len(ip):]
	body := l4[len(tcp):]
	fmt.Println("接收（每层只摘自己的头，不改写里面装的东西）：")
	fmt.Printf("摘以太网头 → %d 字节，类型 0x%04x 交给 IPv4\n", len(l3), be16(eth[12], eth[13]))
	fmt.Printf("摘 IP 头 → %d 字节，协议号 %d 交给 TCP\n", len(l4), ip[9])
	fmt.Printf("摘 TCP 头 → %d 字节，目的端口 %d 交给监听它的应用\n", len(body), be16(tcp[2], tcp[3]))
	fmt.Printf("应用读到 %q；内核没有 process_http，HTTP 由应用自己解析\n", firstLine)
}
