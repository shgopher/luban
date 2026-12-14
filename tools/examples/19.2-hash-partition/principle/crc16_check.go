// Redis Cluster 用的 CRC16-CCITT-FALSE：多项式 0x1021、初值 0、不反射。
// 校验：CRC16(key) % 16384 是否等于 redis-cli CLUSTER KEYSLOT 的回显。
// 有 hash tag 时，Redis 只对 {} 内的子串做 CRC16，而不是整个 key。
//go:build ignore

package main

import (
	"fmt"
	"strings"
)

// redisSlot 复刻 Redis 的 keyHashSlot：有 {} 时只哈希第一对大括号内的内容。
func redisSlot(key string) uint16 {
	if i := strings.IndexByte(key, '{'); i >= 0 {
		if j := strings.IndexByte(key[i+1:], '}'); j >= 0 && j > 0 {
			key = key[i+1 : i+1+j]
		}
	}
	return crc16([]byte(key)) % 16384
}

func crc16(data []byte) uint16 {
	var crc uint16
	for _, b := range data {
		crc ^= uint16(b) << 8
		for i := 0; i < 8; i++ {
			if crc&0x8000 != 0 {
				crc = crc<<1 ^ 0x1021
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}

func main() {
	for _, k := range []string{"user:1001", "user:1002", "order:1001", "user:{42}:name", "user:{42}:age", "user:{43}:name"} {
		c := crc16([]byte(k))
		fmt.Printf("%-18s CRC16(full)=0x%04X  full%%16384=%-6d redisSlot=%d\n",
			k, c, c%16384, redisSlot(k))
	}
}
