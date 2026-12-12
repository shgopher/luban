// Package slot 提供 Redis Cluster 的槽号计算：CRC16-XMODEM 后对 16384 取余。
package slot

// Of 返回 key 所属的槽号（0..16383）。带 Hash Tag 时只对花括号内的部分算哈希。
func Of(key string) int {
	return CRC16(hashPart(key)) % 16384
}

// hashPart 取 Hash Tag：第一个 '{' 之后、且后面还有 '}' 时，只哈希这一段。
func hashPart(key string) string {
	if i := indexByte(key, '{'); i >= 0 {
		if j := indexByte(key[i+1:], '}'); j > 0 {
			return key[i+1 : i+1+j]
		}
	}
	return key
}

func indexByte(s string, b byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == b {
			return i
		}
	}
	return -1
}

// CRC16 是 Redis 用的 CRC16-XMODEM：多项式 0x1021，初值 0，无反射。
func CRC16(s string) int {
	x := 0
	for i := 0; i < len(s); i++ {
		x ^= int(s[i]) << 8
		for b := 0; b < 8; b++ {
			if x&0x8000 != 0 {
				x = (x << 1) ^ 0x1021
			} else {
				x <<= 1
			}
			x &= 0xffff
		}
	}
	return x
}
