// 原理版：每个 slot 三张票，多数派=2；值用 1=a,2=b,3=c,4=X 记。
package main

import "fmt"

type a [3]int // promised, acceptedN, acceptedV

func s(v int) string { return []string{"", "a", "b", "c", "X"}[v] }
func p1(c []a, n int) int {
	if c[0][1] >= c[1][1] {
		c[0][0] = n
		return c[0][2]
	}
	c[1][0] = n
	return c[1][2]
}
func p2(c []a, n, v int) {
	for i := range c {
		if n >= c[i][0] {
			c[i] = a{n, n, v}
		}
	}
}
func chosen(c []a) int {
	if c[0][2] == c[1][2] {
		return c[0][2]
	}
	return 0
}

func main() {
	log := make([][]a, 3)
	for i := range log {
		log[i] = []a{{}, {}, {}}
	}
	for i, v := range []int{1, 2, 3} {
		p2(log[i][:2], i+1, v) // A3 掉线
	}
	fmt.Printf("L1：slot1..3 chosen=[%s %s %s]，A3 掉线\n", s(chosen(log[0])), s(chosen(log[1])), s(chosen(log[2])))
	bad := append([]a{}, log[2]...)
	p2(bad, 10, 4)
	fmt.Printf("跳过阶段1：slot3 chosen=%s（已选定的 c 被覆盖）\n", s(chosen(bad)))
	good := append([]a{}, log[2]...)
	inherit := p1(good, 10)
	p2(good, 10, inherit)
	fmt.Printf("先跑阶段1：继承 %s，slot3 chosen=%s\n", s(inherit), s(chosen(good)))
}
