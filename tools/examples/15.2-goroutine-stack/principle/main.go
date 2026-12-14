// 15.2 原理版：把「连续栈翻倍 + 复制 + 修正指针」做成可手算的整数账。
// 不取时间、不用随机数、不依赖真实 goroutine 调度；只模拟一次栈增长与一次缩容。
package main

import "fmt"

type stack struct {
	cap, used int
	pointers  []int // 指向栈内偏移的地址，复制后偏移不变，绝对地址跟着基址变
}

func (s *stack) grow(to int) {
	fmt.Printf("grow %d->%d copy=%d rewrite=%d\n", s.cap, to, s.used, len(s.pointers))
	s.cap = to
}

func (s *stack) shrink(to int) {
	fmt.Printf("shrink %d->%d copy=%d rewrite=%d\n", s.cap, to, s.used, len(s.pointers))
	s.cap = to
}

func main() {
	// 起点：2KB 栈已用 1536 字节，栈内有 3 个指向栈内的指针。
	s := &stack{cap: 2048, used: 1536, pointers: []int{0, 512, 1536}}
	need := 768 // 新调用需要 768 字节，1536+768=2304 > 2048，触发翻倍。
	for s.used+need > s.cap {
		s.grow(s.cap * 2)
	}
	s.used += need
	fmt.Printf("after push used=%d cap=%d free=%d\n", s.used, s.cap, s.cap-s.used)

	// 调用返回后已用降到 768；GC 看到 768 < 4096/4=1024，缩回 2048。
	s.used = 768
	if s.used < s.cap/4 && s.cap > 2048 {
		s.shrink(s.cap / 2)
	}
	fmt.Printf("after shrink used=%d cap=%d free=%d\n", s.used, s.cap, s.cap-s.used)
}
