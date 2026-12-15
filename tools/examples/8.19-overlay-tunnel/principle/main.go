// 原理版：把 VNI 写进 8 字节 VXLAN 头，再从字节里读回来；不依赖内核。
package main

import (
	"encoding/binary"
	"fmt"
)

func enc(vni uint32, payload string) []byte {
	h := make([]byte, 8)
	h[0] = 0x08 // I 位 = 1：后面 24 位 VNI 有效
	binary.BigEndian.PutUint32(h[4:8], vni<<8) // VNI 占 h[4:7]，h[7] 保留
	return append(h, []byte(payload)...)
}

func dec(pkt []byte) (uint32, string) {
	h, body := pkt[:8], string(pkt[8:])
	v := uint32(h[4])<<16 | uint32(h[5])<<8 | uint32(h[6])
	return v, body
}

func main() {
	pkt := enc(101, "tenant=42:hello")
	vni, body := dec(pkt)
	fmt.Printf("packet = % x\n", pkt)
	fmt.Printf("VNI = %d, payload = %s\n", vni, body)
	fmt.Printf("VXLAN 8B header: flags=0x%02x VNI=0x%06x reserved=0x%02x\n", pkt[0], vni, pkt[7])
	fmt.Println("overhead(B): GRE=24, GRE+key=28, VXLAN=50")
	n := 10
	fmt.Printf("networks=%d: GRE tunnels=%d, VXLAN VTEPs=%d\n", n, n*(n-1)/2, n)
}
