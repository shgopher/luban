package main

import (
	"math"
	"math/bits"
)

// hll：HyperLogLog，寄存器真的按 6 bit/桶打包。
//
// p 位选桶（m = 2^p），其余位做「前导零 + 1」得到秩 r。每个桶只留见过的
// 最大 r。逻辑内存是 m*6 bit，实际用 ceil(m*6/8) 字节的 []byte 存。
// 6 bit 可表示 0..63；p >= 10 时剩余位数不超过 55，秩不会越过 63。
type hll struct {
	p    uint32
	m    uint32
	seed uint64
	reg  []byte // 每桶 6 bit 紧凑排列，不是 1 字节/桶
}

func newHLL(p uint32, seed uint64) *hll {
	m := uint32(1) << p
	return &hll{
		p:    p,
		m:    m,
		seed: seed,
		reg:  make([]byte, (int(m)*6+7)/8),
	}
}

// get：读第 i 个 6 bit 寄存器。按「低位在前」的位序：第 i 个寄存器从
// 总 bit i*6 开始；6 位可能跨两个字节，跨了就拼下一个字节的低位。
func (h *hll) get(i uint32) uint8 {
	bit := i * 6
	b, sh := bit/8, bit%8
	v := uint16(h.reg[b]) >> sh
	if sh > 2 { // 6 位跨过字节边界
		v |= uint16(h.reg[b+1]) << (8 - sh)
	}
	return uint8(v & 0x3f)
}

// set：只改这 6 位，不碰相邻寄存器；跨字节时把两个字节一起读改写回。
func (h *hll) set(i uint32, r uint8) {
	bit := i * 6
	b, sh := bit/8, bit%8
	cur := uint16(h.reg[b])
	if sh > 2 {
		cur |= uint16(h.reg[b+1]) << 8
	}
	cur = (cur &^ (uint16(0x3f) << sh)) | (uint16(r&0x3f) << sh)
	h.reg[b] = byte(cur)
	if sh > 2 {
		h.reg[b+1] = byte(cur >> 8)
	}
}

// add：高 p 位选桶，剩下的位里数前导零，+1 作秩；桶里只留最大值。
func (h *hll) add(x uint64) {
	hx := mix(x ^ h.seed)
	idx := uint32(hx >> (64 - h.p))
	r := uint8(bits.LeadingZeros64(hx<<h.p) + 1)
	if r > 63 { // 6 bit 上限；p >= 10 时实际不可能到这里
		r = 63
	}
	if r > h.get(idx) {
		h.set(idx, r)
	}
}

func (h *hll) zeros() (z int) {
	for i := uint32(0); i < h.m; i++ {
		if h.get(i) == 0 {
			z++
		}
	}
	return
}

// raw：调和平均的倒数 × m²，再乘桶数修正系数 alpha。
func (h *hll) raw() float64 {
	var s float64
	for i := uint32(0); i < h.m; i++ {
		s += math.Ldexp(1, -int(h.get(i))) // 2^-r
	}
	alpha := 0.7213 / (1 + 1.079/float64(h.m))
	return alpha * float64(h.m) * float64(h.m) / s
}

// estimate：小基数走线性计数。桶还没填满时 raw 的偏差是几十倍，不是几个百分点。
func (h *hll) estimate() float64 {
	e := h.raw()
	if e <= 2.5*float64(h.m) {
		if z := h.zeros(); z > 0 {
			return float64(h.m) * math.Log(float64(h.m)/float64(z))
		}
	}
	return e
}

// merge：把另一个同 p 的 HLL 逐桶取 max。HLL 的并集只需寄存器 max，
// 不用重扫原始数据，这是它在分布式 UV 里能按分片合并的基础。
func (h *hll) merge(o *hll) {
	if h.p != o.p {
		panic("hll: merge 的两个实例 p 不一致")
	}
	for i := uint32(0); i < h.m; i++ {
		if v := o.get(i); v > h.get(i) {
			h.set(i, v)
		}
	}
}

func (h *hll) memoryBytes() int { return len(h.reg) }

func (h *hll) logicalBits() int { return int(h.m) * 6 }
