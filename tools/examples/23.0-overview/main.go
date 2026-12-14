// 第 23 章概论的整数账：漂移半宽、Lamport、向量时钟、HLC、TrueTime 区间。
// 全部用整数运算，不取系统时间、不联网、不用随机数，任何机器上输出逐字一致。
package main

import "fmt"

// driftMicros: 100ppm 表示每秒偏 100/1e6 秒 = 100µs，故 µs = ppm × 秒数。
func driftMicros(ppm, periodSec int) (epsilonUs, waitUs int) {
	epsilonUs = ppm * periodSec
	return epsilonUs, 2 * epsilonUs
}

// lamport: 本地事件加一；收到消息先追平对方，再进一。
func lamport(local, received int, hasMsg bool) int {
	if hasMsg && received > local {
		local = received
	}
	return local + 1
}

// vectorBefore: 逐位 <= 且至少有一位严格小，才是「a 先于 b」。
func vectorBefore(a, b []int) bool {
	strict := false
	for i := range a {
		if a[i] > b[i] {
			return false
		}
		if a[i] < b[i] {
			strict = true
		}
	}
	return strict
}

func concurrent(a, b []int) bool {
	return !vectorBefore(a, b) && !vectorBefore(b, a)
}

// hlcLocal: 物理分量取 now 与 lastPT 的较大者；不前进时逻辑计数加一。
func hlcLocal(now, lastPT, lastL int) (pt, l int) {
	if now > lastPT {
		return now, 0
	}
	return lastPT, lastL + 1
}

// clockAt: base 是当天 10:00:00.010 的微秒数，加上偏移后写成 HH:MM:SS.ffffff。
func clockAt(base, offsetUs int) string {
	total := base + offsetUs
	sec := total / 1_000_000
	frac := total % 1_000_000
	return fmt.Sprintf("%02d:%02d:%02d.%06d", (sec/3600)%24, (sec/60)%60, sec%60, frac)
}

func main() {
	for _, period := range []int{8, 64, 300} {
		eps, wait := driftMicros(100, period)
		fmt.Printf("漂移周期 %ds: epsilon=%dus wait=%dus\n", period, eps, wait)
	}

	a := lamport(0, 0, false)
	b := lamport(a, 0, false)
	c := lamport(0, b, true)
	d := lamport(c, 0, false)
	e1 := lamport(0, 0, false)
	e2 := lamport(e1, 0, false)
	e3 := lamport(e2, 0, false)
	fmt.Printf("Lamport: a=%d b=%d c=%d d=%d e1=%d e2=%d e3=%d\n", a, b, c, d, e1, e2, e3)
	fmt.Printf("Lamport 判定: b->c=%t a||e1=%t a/e3=%s d/e3=%s\n",
		b < c, a == e1, "no-cause", "no-cause")

	va := []int{1, 0, 0}
	vb := []int{2, 0, 0}
	vc := []int{2, 1, 0}
	vd := []int{2, 2, 0}
	ve := []int{0, 0, 1}
	fmt.Printf("向量 %v %v %v %v %v\n", va, vb, vc, vd, ve)
	fmt.Printf("向量判定: b->c=%t a||e=%t d||e=%t\n",
		vectorBefore(vb, vc), concurrent(va, ve), concurrent(vd, ve))

	p1, l1 := hlcLocal(100, 0, 0)
	p2, l2 := hlcLocal(100, p1, l1)
	p3, l3 := hlcLocal(101, p2, l2)
	p4, l4 := hlcLocal(99, p3, l3) // 回拨：now=99 < lastPT=101
	fmt.Printf("HLC: (%d,%d)->(%d,%d)->(%d,%d) 回拨后=(%d,%d)\n", p1, l1, p2, l2, p3, l3, p4, l4)

	base := 10*3600*1_000_000 + 10_000 // 10:00:00.010 的微秒数
	eps, _ := driftMicros(100, 8)      // 800µs
	aEarliest, aLatest := base-eps, base+eps
	bEarliest, bLatest := base+2000-eps, base+2000+eps // B 的读数比 A 晚 2ms
	fmt.Printf("TrueTime A: [%s, %s] 宽=%.3fms\n",
		clockAt(0, aEarliest), clockAt(0, aLatest), float64(aLatest-aEarliest)/1000)
	fmt.Printf("TrueTime B: [%s, %s]（B 读数晚 2ms）\n",
		clockAt(0, bEarliest), clockAt(0, bLatest))
	fmt.Printf("TrueTime 判定: A.latest<B.earliest=%t；只有此式成立才敢说 A 先于 B\n",
		aLatest < bEarliest)
}
