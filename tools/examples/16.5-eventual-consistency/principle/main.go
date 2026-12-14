// 16.5 原理版：把「最终一致」拆成两笔账——G-Counter 的收敛与 LWW 的正确性。
// 只用标准库，不取时间、不取随机数；任何机器任何 Go 版本输出逐字相同。
package main

import "fmt"

type replica struct {
	name    string
	counter [2]uint64 // 每个副本一个分量，A 记自己加了多少，B 记自己加了多少
	value   string    // LWW 寄存器里存的值
	stamp   int64     // 比较用的「时间戳」，也可以是写序号
}

func (r *replica) total() uint64 { return r.counter[0] + r.counter[1] }

// G-Counter 的合并：逐分量取最大。交换、结合、幂等，重复合并不会再加一次。
func (r *replica) mergeCounter(o replica) {
	for i := range r.counter {
		if o.counter[i] > r.counter[i] {
			r.counter[i] = o.counter[i]
		}
	}
}

// LWW 的合并：谁的比较值大谁赢；相等时用副本名字打破平局，保证两边结论一样。
func (r *replica) mergeLWW(o replica) {
	if o.stamp > r.stamp || (o.stamp == r.stamp && o.name > r.name) {
		r.value, r.stamp = o.value, o.stamp
	}
}

func (r replica) show() string {
	return fmt.Sprintf("计数=%d 值=%s(ts=%d)", r.total(), r.value, r.stamp)
}

func main() {
	// 分区：A 收到 3 次点赞，B 收到 2 次；两边互相看不见
	a := replica{name: "A", counter: [2]uint64{3, 0}, value: "A:第3次写", stamp: 203}
	b := replica{name: "B", counter: [2]uint64{0, 2}, value: "B:第5次写", stamp: 105}
	fmt.Println("分区中  A", a.show(), "| B", b.show())

	// 恢复通信：先 A 收 B，再 B 收 A
	a.mergeCounter(b)
	b.mergeCounter(a)
	a.mergeLWW(b)
	b.mergeLWW(a)
	fmt.Println("合并一次 A", a.show(), "| B", b.show())

	// 同一批数据再互传一次：G-Counter 不变，LWW 也不变
	a.mergeCounter(b)
	b.mergeCounter(a)
	a.mergeLWW(b)
	b.mergeLWW(a)
	fmt.Println("重复合并 A", a.show(), "| B", b.show())

	// 反过来先让 B 收 A：结果仍相同
	x := replica{name: "A", counter: [2]uint64{3, 0}, value: "A:第3次写", stamp: 203}
	y := replica{name: "B", counter: [2]uint64{0, 2}, value: "B:第5次写", stamp: 105}
	y.mergeCounter(x)
	x.mergeCounter(y)
	y.mergeLWW(x)
	x.mergeLWW(y)
	fmt.Println("反序合并 A", x.show(), "| B", y.show())

	// 只把比较值换成写序号：第 5 次写赢，收敛到真实最后一次写
	x = replica{name: "A", counter: [2]uint64{3, 0}, value: "A:第3次写", stamp: 3}
	y = replica{name: "B", counter: [2]uint64{0, 2}, value: "B:第5次写", stamp: 5}
	x.mergeCounter(y)
	y.mergeCounter(x)
	x.mergeLWW(y)
	y.mergeLWW(x)
	fmt.Println("写序号   A", x.show(), "| B", y.show())
}
