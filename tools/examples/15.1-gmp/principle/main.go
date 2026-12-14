// 教学版 GMP 调度器：只模拟 P 的本地队列、全局队列与偷取顺序。
// 它不是 Go runtime 的复制品：runnext 的特例、netpoll、系统调用解绑都未实现。
package main

import "fmt"

const runqCap = 256 // 真实 runtime.p.runq 的容量

type p struct {
	id      int
	runnext int
	runq    []int
}

type scheduler struct {
	ps     []p
	global []int
	tick   int
}

func (s *scheduler) runqput(pi, g int) {
	pp := &s.ps[pi]
	if pp.runnext == 0 {
		pp.runnext = g // 刚 go 出来的 G 优先跑
		return
	}
	if len(pp.runq) < runqCap {
		pp.runq = append(pp.runq, g)
		return
	}
	half := len(pp.runq) / 2 // 本地满：搬一半到全局队列
	s.global = append(s.global, pp.runq[:half]...)
	pp.runq = append(pp.runq[half:], g)
}

func (s *scheduler) steal(thief int) (int, bool) {
	for _, victim := range []int{1, 0} { // 固定顺序，保证可复跑
		if victim == thief {
			continue
		}
		v := &s.ps[victim]
		n := len(v.runq) / 2 // 教学版：偷一半，下取整
		if n == 0 {
			continue
		}
		stolen := append([]int(nil), v.runq[:n]...)
		v.runq = append([]int(nil), v.runq[n:]...)
		// 偷到的一半里，第一个马上执行，其余放进偷取者的本地队列。
		s.ps[thief].runq = append(s.ps[thief].runq, stolen[1:]...)
		return stolen[0], true
	}
	return 0, false
}

func (s *scheduler) schedule(pi int) (int, string) {
	s.tick++
	pp := &s.ps[pi]
	if pp.runnext != 0 {
		g := pp.runnext
		pp.runnext = 0
		return g, "runnext"
	}
	if len(pp.runq) > 0 {
		g := pp.runq[0]
		pp.runq = pp.runq[1:]
		return g, "本地队列"
	}
	if s.tick%61 == 0 && len(s.global) > 0 {
		g := s.global[0]
		s.global = s.global[1:]
		return g, "全局队列(第61次)"
	}
	if g, ok := s.steal(pi); ok {
		return g, "偷取"
	}
	return 0, "休眠"
}

func main() {
	s := &scheduler{ps: []p{{id: 0}, {id: 1}}, tick: 56, global: []int{99}}
	for _, g := range []int{1, 2, 3, 4} {
		s.runqput(0, g)
	}
	for _, g := range []int{5, 6, 7} {
		s.runqput(1, g)
	}
	fmt.Println("输入：P0 runnext=1 runq=[2 3 4]；P1 runnext=5 runq=[6 7]；全局=[99]；tick=56")
	for i := 1; i <= 8; i++ {
		g, how := s.schedule(0)
		if g == 0 {
			fmt.Printf("第%d次：%s\n", i, how)
			break
		}
		fmt.Printf("第%d次：G%d ← %s\n", i, g, how)
	}
}
