package main

import "fmt"

// Clock 是一台“事件计数器”：每个事件前先加一，收到消息时先追平再进一。
type Clock struct{ v uint64 }

func (c *Clock) Tick(who, event string) uint64 {
	c.v++
	fmt.Printf("p%s %s=%d\n", who, event, c.v)
	return c.v
}

func (c *Clock) Recv(who, event string, remote uint64) uint64 {
	if remote > c.v { // 追平发送方：max(本地, 消息里的值)
		c.v = remote
	}
	c.v++ // 接收本身也是一个新事件
	fmt.Printf("p%s %s=%d (recv %d)\n", who, event, c.v, remote)
	return c.v
}

func main() {
	p1, p2, p3 := &Clock{}, &Clock{}, &Clock{}
	a := p1.Tick("1", "a")
	b := p1.Tick("1", "b")         // 发送 m 的事件，把 b=2 随消息带走
	c := p2.Recv("2", "c", b)      // p2 收到 m
	d := p2.Tick("2", "d")
	e1 := p3.Tick("3", "e1")       // p3 与另外两台没有消息往来
	e2 := p3.Tick("3", "e2")
	e3 := p3.Tick("3", "e3")

	fmt.Printf("b->c: C(b)=%d < C(c)=%d => %v\n", b, c, b < c)
	fmt.Printf("a||e1: C(a)=%d == C(e1)=%d => %v\n", a, e1, a == e1)
	fmt.Printf("a||e3: C(a)=%d < C(e3)=%d, causality? no\n", a, e3)
	fmt.Printf("d/e3: C(d)=%d > C(e3)=%d, causality? no\n", d, e3)
	fmt.Printf("p3 events: e1=%d e2=%d e3=%d (independent)\n", e1, e2, e3)
}
