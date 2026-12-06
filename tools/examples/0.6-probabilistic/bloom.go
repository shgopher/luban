package main

// bloom：位数组布隆过滤器。m 是总位数，k 是每个 key 的哈希次数。
//
// 这里不用 k 个独立哈希函数，而是 double hashing：只算 h1、h2，
// 第 i 个位置取 (h1 + i*h2) % m。m 取 64 的倍数，h2 强制为奇数，
// 保证 h2 与 m 互素，位置序列不会退化成一个小循环。
type bloom struct {
	m    uint64 // 总位数
	k    uint32 // 哈希次数
	bits []uint64
}

func newBloom(m uint64, k uint32) *bloom {
	words := (m + 63) / 64
	return &bloom{m: m, k: k, bits: make([]uint64, words)}
}

// hashes：h1 + i*h2 的两个种子。h2 置最低位，既避免 0 也保证奇数。
func (b *bloom) hashes(x uint64) (uint64, uint64) {
	h1 := mix(x)
	return h1, mix(h1) | 1
}

func (b *bloom) add(x uint64) {
	h1, h2 := b.hashes(x)
	for i := uint32(0); i < b.k; i++ {
		pos := (h1 + uint64(i)*h2) % b.m
		b.bits[pos/64] |= 1 << (pos % 64)
	}
}

func (b *bloom) has(x uint64) bool {
	h1, h2 := b.hashes(x)
	for i := uint32(0); i < b.k; i++ {
		pos := (h1 + uint64(i)*h2) % b.m
		if b.bits[pos/64]&(1<<(pos%64)) == 0 {
			return false
		}
	}
	return true
}

func (b *bloom) memoryBytes() uint64 { return b.m / 8 }
