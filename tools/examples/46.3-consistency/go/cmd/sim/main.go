// 46.3 数据一致性分级 · 原理版
// 用一条显式时间线复现三件事：写后读旧、版本倒退（越读越旧）、
// 缓存 TTL 与复制延迟同量级时的新旧交替。每个 tick = 100ms，程序不 sleep，
// 同一份输入每次输出完全一致，方便和正文的手算表逐行对。
package main

import "fmt"

type write struct{ at, ver int }

// master 只追加：版本号单调递增，写入时刻记在日志里。
type master struct {
	log []write
}

func (m *master) set(at int) int {
	v := len(m.log) + 1
	m.log = append(m.log, write{at, v})
	return v
}

func (m *master) latest() int { return len(m.log) }

// asOf 是“某副本在 at 时刻能读到什么”：只有“写入时刻 + 复制延迟 <= at”
// 的写已经落地，之后的写它还不知道。lag 就是这一跳花掉的陈旧预算。
func (m *master) asOf(at, lag int) int {
	v := 0
	for _, w := range m.log {
		if w.at+lag <= at {
			v = w.ver
		}
	}
	return v
}

type cache struct {
	ver, filledAt, ttl int
	ok                 bool
}

func (c *cache) hit(at int) bool { return c.ok && at-c.filledAt < c.ttl }
func (c *cache) fill(at, ver int) {
	c.ver, c.filledAt, c.ok = ver, at, true
}

const tickMS = 100

func ms(t int) string { return fmt.Sprintf("%5dms", t*tickMS) }

// 实验 A：写主库后立刻读从库——复制延迟 1200ms。
func expA() {
	m := &master{}
	w := m.set(0)
	fmt.Println("=== 实验 A：写后读（从库复制延迟 1200ms）===")
	fmt.Printf("%s 写主库            → 版本 %d\n", ms(0), w)
	for _, t := range []int{0, 5, 10, 13} {
		got := m.asOf(t, 12)
		mark := "✓ 与主库一致"
		if got < m.latest() {
			mark = fmt.Sprintf("✗ 旧了 %d 个版本", m.latest()-got)
		}
		fmt.Printf("%s 读从库(lag 12)   → 版本 %d  %s\n", ms(t), got, mark)
	}
	fmt.Println()
}

// 实验 B：两个副本延迟不同，交替读——版本会倒退，就是“越读越旧”。
func expB() {
	m := &master{}
	fmt.Println("=== 实验 B：交替读两个延迟不同的副本（lag 4 / lag 20）===")
	fmt.Println("tick  写主库  副本A(lag4)  副本B(lag20)  本次读到的  是否倒退")
	prev := 0
	for t := 0; t <= 40; t += 4 {
		for w := 0; w < 4; w++ { // 每 4 个 tick 内写 4 次，主库版本跑得更快
			m.set(t)
		}
		va, vb := m.asOf(t, 4), m.asOf(t, 20)
		got := va
		who := "A"
		if (t/4)%2 == 1 {
			got, who = vb, "B"
		}
		back := "否"
		if got < prev {
			back = fmt.Sprintf("是（%d → %d）", prev, got)
		}
		fmt.Printf("%4d  %6d  %10d  %11d    %s=%3d     %s\n", t, m.latest(), va, vb, who, got, back)
		prev = got
	}
	fmt.Println()
}

// 实验 C：缓存旁路 + 写后删缓存 + miss 时回填。
// 回填读从库（默认，滞后 1200ms）还是读主库，决定旧值会不会被固化：
// TTL 只决定“被固化的旧值”能活多久，把它拉大只会让脏窗口更长。
func expC(name string, ttl int, backfillMaster bool) {
	m := &master{}
	var c cache
	c.ttl = ttl
	reads, stale := 0, 0
	fmt.Printf("=== 实验 C：%s（lag=1200ms, TTL=%dms, 回填=%s）===\n",
		name, ttl*tickMS, map[bool]string{true: "主库", false: "从库"}[backfillMaster])
	fmt.Println(" tick  读到的版本  主库最新  说明")
	for t := 0; t <= 200; t++ {
		if t%20 == 0 && t > 0 { // 写路径：写主库，然后删缓存（不是更新缓存）
			m.set(t)
			c.ok = false
		}
		if t%3 != 0 {
			continue
		}
		how := "命中"
		got := c.ver
		if !c.hit(t) {
			src := m.asOf(t, 12) // 回填源：从库（默认落后 12 个 tick）
			if backfillMaster {
				src = m.latest()
			}
			c.fill(t, src)
			got = src
			how = "过期→回填"
		}
		reads++
		if got < m.latest() {
			stale++
		}
		if t <= 51 { // 只打印前 5 秒的明细，统计仍覆盖全程
			fmt.Printf("%5d  %10d  %8d  %s\n", t, got, m.latest(), how)
		}
	}
	fmt.Printf("小结：%d 次读，读到旧值 %d 次（%d%%）\n\n", reads, stale, stale*100/reads)
}

func main() {
	expA()
	expB()
	expC("TTL 与复制延迟同量级", 12, false)
	expC("TTL 拉到 10 倍复制延迟", 120, false)
	expC("回填源改成主库", 12, true)
}
