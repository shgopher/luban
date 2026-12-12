// 正文里那段 20–40 行的最小实现，原样可跑：go run ./principle/mini
package main

import (
	"encoding/hex"
	"fmt"
)

// 每字节低 7 位放数据，最高位 1 表示“后面还有字节”。
func varint(v uint64) []byte {
	var out []byte
	for v >= 0x80 {
		out = append(out, byte(v)|0x80)
		v >>= 7
	}
	return append(out, byte(v))
}

// zigzag：-1→1，1→2，-2→3；让小的负数也只占一个字节。
// ^ 是按位异或（两位相同得 0、不同得 1）；不推导它也能直接用这一行。
func zigzag32(v int32) uint64 { return uint64(uint32(v<<1) ^ uint32(v>>31)) }

// tag =（字段编号 << 3）| 线格式（0=varint，2=长度前缀）。
func key(field, wire int) []byte { return varint(uint64(field)<<3 | uint64(wire)) }

func main() {
	var neg int32 = -1
	k := key(1, 0)
	raw := varint(uint64(neg))
	zig := varint(zigzag32(neg))
	fmt.Printf("int32 -1: tag=%s + varint=%s = %d B\n", hex.EncodeToString(k), hex.EncodeToString(raw), len(k)+len(raw))
	fmt.Printf("sint32 -1: tag=%s + zigzag=%s = %d B\n", hex.EncodeToString(k), hex.EncodeToString(zig), len(k)+len(zig))
	pos := varint(150)
	fmt.Printf("uint64 150: varint=%s = %d B\n", hex.EncodeToString(pos), len(pos))
	for _, f := range []int{1, 15, 16, 2047} {
		fmt.Printf("field %4d tag=%s (%d B)\n", f, hex.EncodeToString(key(f, 0)), len(key(f, 0)))
	}
}
