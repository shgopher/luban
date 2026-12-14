// 原理版：同一组乱序消息，两种投递策略对照。
// 输入：R0 写 a1；R1 看到 a1 后写 b1（b1 因果依赖 a1）；R2 并发写 c1。
// R2 收到消息的顺序是 c1、b1、a1 —— b1 比它依赖的 a1 先到。
package main

import "fmt"

type msg struct {
	id   string
	from int // 发件副本编号 0/1/2
	vc   [3]int
}

// runNaive 按到达顺序直接投递，不检查依赖。
func runNaive(name string, arrival []msg) {
	log := []string{}
	for _, m := range arrival {
		log = append(log, m.id)
	}
	fmt.Printf("%-14s 朴素投递=%v\n", name, log)
}

// deliverable 判断 m 的依赖是否都已投递。
// 发件副本 s：local[s] 必须正好是 m.vc[s]-1（不重不漏）；
// 其他副本 k：local[k] 必须已追上 m.vc[k]。
func deliverable(m msg, local [3]int) bool {
	for k := 0; k < 3; k++ {
		if k == m.from {
			if local[k] != m.vc[k]-1 {
				return false
			}
		} else if local[k] < m.vc[k] {
			return false
		}
	}
	return true
}

// runCausal 先缓冲依赖未满足的消息，条件满足才投递。
func runCausal(name string, initial [3]int, arrival []msg) {
	local, log := initial, []string{}
	buffered, rounds := 0, 0
	pending := append([]msg{}, arrival...)
	for len(pending) > 0 {
		rounds++
		rest := []msg{}
		moved := false
		for _, m := range pending {
			if deliverable(m, local) {
				log = append(log, m.id)
				for k := 0; k < 3; k++ {
					if m.vc[k] > local[k] {
						local[k] = m.vc[k]
					}
				}
				moved = true
			} else {
				rest = append(rest, m)
				buffered++
			}
		}
		pending = rest
		if !moved {
			break
		}
	}
	fmt.Printf("%-14s 依赖投递=%v 缓冲次数=%d 轮数=%d 时钟=%v\n", name, log, buffered, rounds, local)
}

func main() {
	a1 := msg{"a1", 0, [3]int{1, 0, 0}}
	b1 := msg{"b1", 1, [3]int{1, 1, 0}}
	c1 := msg{"c1", 2, [3]int{0, 0, 1}}
	fmt.Println("输入 a1=[1 0 0] b1=[1 1 0]（依赖 a1） c1=[0 0 1]（并发）；到达顺序 c1,b1,a1")
	runNaive("R2-无依赖检查", []msg{c1, b1, a1})
	runCausal("R2-依赖检查", [3]int{0, 0, 0}, []msg{c1, b1, a1})
}
