package main

import "math"

// cms：Count-Min Sketch。d 行、每行 w 个计数器。
// 插入时 d 个位置各 +1；查询时取 d 个位置的最小值——每行只会因冲突高估，
// 取最小即把污染最少的那一行挑出来，所以估计值恒 >= 真实值。
type cms struct {
	d, w uint32
	cnt  [][]uint32
}

func newCMS(d, w uint32) *cms {
	c := &cms{d: d, w: w, cnt: make([][]uint32, d)}
	for i := range c.cnt {
		c.cnt[i] = make([]uint32, w)
	}
	return c
}

// pos：h + i*h2 派生 d 个位置，不必调 d 次独立哈希。
func (c *cms) pos(x uint64) (uint64, uint64) {
	h := mix(x)
	return h, mix(h)
}

func (c *cms) add(x uint64) {
	h, h2 := c.pos(x)
	for i := uint32(0); i < c.d; i++ {
		c.cnt[i][(h+uint64(i)*h2)%uint64(c.w)]++
	}
}

func (c *cms) estimate(x uint64) uint32 {
	h, h2 := c.pos(x)
	best := uint32(math.MaxUint32)
	for i := uint32(0); i < c.d; i++ {
		if v := c.cnt[i][(h+uint64(i)*h2)%uint64(c.w)]; v < best {
			best = v
		}
	}
	return best
}
