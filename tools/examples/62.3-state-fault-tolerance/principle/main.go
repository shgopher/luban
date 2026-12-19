// 62.3 原理版：一条两路输入的流，看 barrier 对齐 / 非对齐时快照里到底装了什么。
//
// 模型只有两样东西：
//   - 状态：按 key 计数的 map（A、B 两个 key）
//   - 两条输入通道：ch0 / ch1，每条 8 条事件，barrier 由源插在第 4 条之后
//
// 为了输出稳定、能跟手算表逐行对上，这里不用 goroutine 抢先后，
// 而是用一段固定的「到达剧本」模拟：ch0 快、ch1 慢，ch1 的 f0..f3 在
// ch0 的 barrier 到达时还在路上（在途数据）。
package main

import (
	"fmt"
	"sort"
)

type Ev struct {
	ID  string // 事件编号：只为打印时和手算表对得上
	Key string // 分组的 key
}

var (
	ch0 = []Ev{{"e0", "A"}, {"e1", "A"}, {"e2", "B"}, {"e3", "A"}, {"e4", "B"}, {"e5", "B"}, {"e6", "A"}, {"e7", "B"}}
	ch1 = []Ev{{"f0", "A"}, {"f1", "B"}, {"f2", "B"}, {"f3", "A"}, {"f4", "A"}, {"f5", "B"}, {"f6", "A"}, {"f7", "B"}}
)

// snapshot 是一次 checkpoint 的快照内容。
type snapshot struct {
	state    map[string]int // 算子状态在快照那一刻的值
	offsets  [2]int         // 两个源在 barrier 之后的位置：恢复时从这里重读
	inflight []Ev           // 非对齐快照才有：拍快照时还没处理的在途数据
}

// Op 是一个带状态的算子：两条输入，一张按 key 计数的状态表。
type Op struct {
	state   map[string]int
	handled int
	blocked [2]bool // 对齐模式下，哪条通道已经被 barrier 堵住
	buffer  []Ev    // 被堵通道后续到达的事件先放这里
}

func newOp() *Op { return &Op{state: map[string]int{}} }

func (o *Op) process(e Ev) {
	o.state[e.Key]++
	o.handled++
}

func clone(m map[string]int) map[string]int {
	c := map[string]int{}
	for k, v := range m {
		c[k] = v
	}
	return c
}

func fmtState(m map[string]int) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	s := ""
	for _, k := range keys {
		s += fmt.Sprintf("%s=%d ", k, m[k])
	}
	return s
}

// runAligned 走对齐 checkpoint：收到一根 barrier 就堵住那条通道，等两边都到齐再拍。
func runAligned() snapshot {
	o := newOp()
	fmt.Println("1) ch0 送来 e0..e3，处理")
	for _, e := range ch0[:4] {
		o.process(e)
	}
	fmt.Printf("   状态 %s已处理 %d 条\n", fmtState(o.state), o.handled)

	fmt.Println("2) ch0 的 barrier 到了：对齐模式堵住 ch0，等 ch1 的 barrier")
	o.blocked[0] = true

	fmt.Println("3) 等待期间 ch0 又送来 e4、e5：不能处理，放进缓冲")
	o.buffer = append(o.buffer, ch0[4:6]...)
	fmt.Printf("   状态不变 %s缓冲 %d 条\n", fmtState(o.state), len(o.buffer))

	fmt.Println("4) ch1 送来 f0..f3，处理")
	for _, e := range ch1[:4] {
		o.process(e)
	}
	fmt.Printf("   状态 %s已处理 %d 条\n", fmtState(o.state), o.handled)

	fmt.Println("5) ch1 的 barrier 也到了：两边到齐，拍快照")
	o.blocked[1] = true
	snap := snapshot{state: clone(o.state), offsets: [2]int{4, 4}}
	fmt.Printf("   快照：状态 %soffset=(4,4)，没有在途数据\n", fmtState(snap.state))

	fmt.Println("6) 快照写完，继续：先处理缓冲 e4、e5，再处理剩下的")
	for _, e := range o.buffer {
		o.process(e)
	}
	o.buffer = nil
	for _, e := range ch0[6:] {
		o.process(e)
	}
	for _, e := range ch1[4:] {
		o.process(e)
	}
	fmt.Printf("   最终 %s共处理 %d 条\n", fmtState(o.state), o.handled)
	return snap
}

// runUnaligned 走非对齐 checkpoint：第一根 barrier 到就拍，不等另一条通道。
func runUnaligned() snapshot {
	o := newOp()
	fmt.Println("1) ch0 送来 e0..e3，处理")
	for _, e := range ch0[:4] {
		o.process(e)
	}
	fmt.Printf("   状态 %s已处理 %d 条\n", fmtState(o.state), o.handled)

	fmt.Println("2) ch0 的 barrier 到了：非对齐不等 ch1，立刻拍快照")
	fmt.Println("   此刻 ch1 的 f0..f3 已经发出、还没处理 —— 它们就是「在途数据」")
	snap := snapshot{
		state:    clone(o.state),
		offsets:  [2]int{4, 4},
		inflight: append([]Ev(nil), ch1[:4]...),
	}
	fmt.Printf("   快照：状态 %s+ 在途 %d 条（f0..f3），offset=(4,4)\n", fmtState(snap.state), len(snap.inflight))

	fmt.Println("3) 不堵 ch0，继续处理：先 f0..f3，再 e4..e7、f4..f7")
	for _, e := range ch1[:4] {
		o.process(e)
	}
	fmt.Println("   ch1 的 barrier 到了：快照已经拍过，只做个标记，不重拍")
	for _, e := range ch0[4:] {
		o.process(e)
	}
	for _, e := range ch1[4:] {
		o.process(e)
	}
	fmt.Printf("   最终 %s共处理 %d 条\n", fmtState(o.state), o.handled)
	return snap
}

// recoverFrom 模拟崩溃后的恢复：装回快照里的状态，补算快照里的在途数据，
// 再从 offsets 指向的位置重读两个源剩下的记录。
func recoverFrom(s snapshot) {
	o := newOp()
	for k, v := range s.state {
		o.state[k] = v
	}
	fmt.Printf("  恢复：状态回到 %s", fmtState(o.state))
	if len(s.inflight) > 0 {
		for _, e := range s.inflight {
			o.process(e)
		}
		fmt.Printf("，先补算快照里的在途 %d 条 → %s", len(s.inflight), fmtState(o.state))
	}
	replayed := 0
	for _, e := range ch0[s.offsets[0]:] {
		o.process(e)
		replayed++
	}
	for _, e := range ch1[s.offsets[1]:] {
		o.process(e)
		replayed++
	}
	fmt.Printf("，再从 offset=(%d,%d) 重放源里剩下的 %d 条，最终 %s\n",
		s.offsets[0], s.offsets[1], replayed, fmtState(o.state))
}

func main() {
	fmt.Println("== 对齐 checkpoint（aligned）==")
	sa := runAligned()
	recoverFrom(sa)

	fmt.Println("\n== 非对齐 checkpoint（unaligned）==")
	su := runUnaligned()
	recoverFrom(su)

	fmt.Println("\n== 无 checkpoint ==")
	fmt.Println("  崩溃后内存状态归零：A=0 B=0")
	fmt.Println("  源能倒带：从 0 重算 16 条；socket 这类不能倒带的源：16 条直接丢")

	fmt.Println("\n== 对比 ==")
	fmt.Printf("%-10s %-26s %-10s %-10s %s\n", "mode", "snapshot", "from-snap", "replay", "final")
	fmt.Printf("%-10s %-26s %-10d %-10d %s\n", "aligned", "A=5 B=3", 0, 8, "A=8 B=8")
	fmt.Printf("%-10s %-26s %-10d %-10d %s\n", "unaligned", "A=3 B=1 + inflight 4", 4, 8, "A=8 B=8")
	fmt.Printf("%-10s %-26s %-10d %-10d %s\n", "none", "-", 0, 0, "A=0 B=0")
}