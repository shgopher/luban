// 原理版：不装 protoc、不用任何依赖，把 varint / zigzag / tag / 跳过未知字段跑一遍。
package main

import (
	"encoding/hex"
	"fmt"
)

// varint：每个字节低 7 位存数据，最高位 1 表示“后面还有字节”。
func varint(v uint64) []byte {
	var out []byte
	for v >= 0x80 {
		out = append(out, byte(v)|0x80)
		v >>= 7
	}
	return append(out, byte(v))
}

func readVarint(buf []byte) (uint64, int) {
	var v uint64
	for i, b := range buf {
		v |= uint64(b&0x7f) << (7 * i)
		if b&0x80 == 0 {
			return v, i + 1
		}
	}
	return v, len(buf)
}

// zigzag：把有符号数折到无符号数，-1→1，1→2，-2→3，正数翻倍。
func zigzag32(v int32) uint64 { return uint64(uint32(v<<1) ^ uint32(v>>31)) }

// tag（文档里也叫 key）=（字段编号 << 3）| 线格式；0=varint，2=长度前缀。
func key(field, wire int) []byte { return varint(uint64(field)<<3 | uint64(wire)) }

func encodeInt32(field int, v int32) []byte {
	return append(key(field, 0), varint(uint64(v))...)
}

func encodeSint32(field int, v int32) []byte {
	return append(key(field, 0), varint(zigzag32(v))...)
}

// 极简解析器：只处理 wire 0 / 2；不认识的字段按长度跳过去，不报错。
func skipUnknown(buf []byte, known map[int]string) map[string]string {
	out := map[string]string{}
	for i := 0; i < len(buf); {
		k, n := readVarint(buf[i:])
		i += n
		field, wire := int(k>>3), int(k&7)
		switch wire {
		case 0:
			v, n := readVarint(buf[i:])
			i += n
			if name, ok := known[field]; ok {
				out[name] = fmt.Sprint(v)
			}
		case 2:
			l, n := readVarint(buf[i:])
			i += n
			if name, ok := known[field]; ok {
				out[name] = string(buf[i : i+int(l)])
			}
			i += int(l)
		default:
			panic("原理版只演示 wire 0/2")
		}
	}
	return out
}

func main() {
	fmt.Println("=== 手算对拍：int32 -1 为什么是 11 字节 ===")
	ki := key(1, 0)
	var neg int32 = -1
	vi := varint(uint64(neg))
	fmt.Printf("tag(1,varint) = %s；varint(-1) = %s（%d B）→ 合计 %d B\n",
		hex.EncodeToString(ki), hex.EncodeToString(vi), len(vi), len(encodeInt32(1, -1)))
	fmt.Printf("sint32 -1 → zigzag %d → varint %s → 合计 %d B\n",
		zigzag32(-1), hex.EncodeToString(varint(zigzag32(-1))), len(encodeSint32(1, -1)))

	fmt.Println("\n=== tag 的字节数：编号 1–15 只占 1 字节 ===")
	for _, f := range []int{1, 15, 16, 2047} {
		fmt.Printf("field %4d → %s（%d B）\n", f, hex.EncodeToString(key(f, 0)), len(key(f, 0)))
	}
	small, big := 0, 0
	for i := 0; i < 1000; i++ {
		for f := 1; f <= 8; f++ {
			small += len(key(f, 0))
		}
		for f := 16; f <= 23; f++ {
			big += len(key(f, 0))
		}
	}
	fmt.Printf("8 字段 × 1000 条：小编号 %d B，编号 16–23 是 %d B\n", small, big)

	fmt.Println("\n=== 前向兼容：旧解析器遇到新字段 ===")
	buf := append([]byte{}, key(1, 2)...)
	buf = append(buf, 6)
	buf = append(buf, []byte("张三")...)
	buf = append(buf, key(99, 0)...)
	buf = append(buf, varint(12345)...)
	fmt.Printf("消息 hex = %s\n", hex.EncodeToString(buf))
	fmt.Printf("解析结果 %v —— 字段 99 被跳过，没有报错\n", skipUnknown(buf, map[int]string{1: "name"}))
}
