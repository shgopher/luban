// 原理版：把 Gorilla 的"差分再差分 + XOR"真正编成比特流，而不是估算字节数。
// 不依赖任何组件：go run main.go
package main

import (
	"fmt"
	"math"
)

type bits struct {
	buf []byte
	n   int
}

func (b *bits) put(v uint64, width int) {
	for i := width - 1; i >= 0; i-- {
		if b.n%8 == 0 {
			b.buf = append(b.buf, 0)
		}
		if (v>>uint(i))&1 == 1 {
			b.buf[len(b.buf)-1] |= 1 << uint(7-b.n%8)
		}
		b.n++
	}
}

// Gorilla 时间戳：首点原样 64 位；其后 delta-of-delta 按区间变长编码。
func encodeTS(w *bits, ts []int64, trace bool) {
	var prevD int64
	for i, t := range ts {
		if i == 0 {
			w.put(uint64(t), 64)
			mark = w.n // 首点 64 位是基线，不计入增量的位数
			continue
		}
		d := t - ts[i-1]
		dod := d - prevD
		prevD = d
		switch {
		case dod == 0:
			w.put(0, 1)
		case dod >= -63 && dod <= 64:
			w.put(2, 2)
			w.put(uint64(dod)&0x7f, 7)
		case dod >= -255 && dod <= 256:
			w.put(6, 3)
			w.put(uint64(dod)&0x1ff, 9)
		default:
			w.put(15, 4)
			w.put(uint64(dod), 32)
		}
		if trace {
			fmt.Printf("  ts[%d]=%d  delta=%d  DoD=%d  -> %d bit\n", i, t, d, dod, w.n-prevBits(w))
		}
	}
}

// 记录上一步位数，便于 trace 打印每条增量。
var mark int

func prevBits(w *bits) int { m := mark; mark = w.n; return m }

// Gorilla 浮点值：首点原样 64 位；其后与前一个值 XOR，只存有效位。
func encodeVals(w *bits, vs []float64, trace bool) {
	var prev uint64
	for i, v := range vs {
		cur := math.Float64bits(v)
		if i == 0 {
			w.put(cur, 64)
		} else {
			x := cur ^ prev
			if x == 0 {
				w.put(0, 1)
			} else {
				lead := leadingZeros(x)
				if lead > 31 {
					lead = 31
				}
				tail := trailingZeros(x)
				meaningful := 64 - lead - tail
				w.put(1, 1)
				w.put(uint64(lead), 5)
				w.put(uint64(meaningful-1), 6)
				w.put(x>>uint(tail), meaningful)
			}
		}
		prev = cur
		if trace {
			fmt.Printf("  v[%d]=%.1f  XOR=%016x  -> %d bit\n", i, v, cur^math.Float64bits(vs[max(0, i-1)]), w.n-prevBits(w))
		}
	}
}

func leadingZeros(x uint64) int {
	if x == 0 {
		return 64
	}
	n := 0
	for x&(1<<63) == 0 {
		x <<= 1
		n++
	}
	return n
}

func trailingZeros(x uint64) int {
	if x == 0 {
		return 64
	}
	n := 0
	for x&1 == 0 {
		x >>= 1
		n++
	}
	return n
}

func main() {
	fmt.Println("== 3 个点的逐笔手算（时间戳秒，值为浮点）==")
	ts := []int64{1000, 1015, 1031}
	vs := []float64{1.0, 1.0, 1.5}
	var b bits
	mark = 0
	encodeTS(&b, ts, true)
	fmt.Printf("  时间戳共 %d bit = %.2f 字节；原始 3×8=24 字节\n", b.n, float64(b.n)/8)
	mark = b.n
	var b2 bits
	mark = 0
	encodeVals(&b2, vs, true)
	fmt.Printf("  值共 %d bit = %.2f 字节；原始 3×8=24 字节\n", b2.n, float64(b2.n)/8)

	fmt.Println("\n== 1000 个点的真实比特流大小 ==")
	bigTS := make([]int64, 1000)
	noise := make([]float64, 1000)
	counter := make([]float64, 1000)
	t := int64(1_700_000_000)
	for i := range bigTS {
		t += 15
		if i%7 == 0 {
			t++ // 每 7 个点抖 1 秒
		}
		bigTS[i] = t
		noise[i] = 50 + 0.001*float64(i%3) // 低位只有 3 种取值
		counter[i] = float64(1000 + i/10)
	}
	var wb bits
	encodeTS(&wb, bigTS, false)
	var wnoise bits
	encodeVals(&wnoise, noise, false)
	var wcounter bits
	encodeVals(&wcounter, counter, false)
	fmt.Printf("  时间戳 %d bit = %.2f 字节/点（原始 8）\n", wb.n, float64(wb.n)/8000)
	fmt.Printf("  低精度浮点 %d bit = %.2f 字节/点（原始 8）\n", wnoise.n, float64(wnoise.n)/8000)
	fmt.Printf("  整数计数器 %d bit = %.2f 字节/点（原始 8）\n", wcounter.n, float64(wcounter.n)/8000)
	fmt.Printf("  合计低精度 %d 字节 = %.2f 字节/点，压缩 %.1f×\n", (wb.n+wnoise.n)/8, float64(wb.n+wnoise.n)/8000, 128000/float64(wb.n+wnoise.n))
	fmt.Printf("  合计计数器 %d 字节 = %.2f 字节/点，压缩 %.1f×\n", (wb.n+wcounter.n)/8, float64(wb.n+wcounter.n)/8000, 128000/float64(wb.n+wcounter.n))
}
