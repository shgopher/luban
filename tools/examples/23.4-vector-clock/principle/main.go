// 向量时钟原理版：三条更新规则 + 一套比较规则，全程用 []int 切片，不依赖任何组件。
// 场景固定为三节点 p1/p2/p3：p1 上 a、b；b 发消息给 p2 产生 c、d；p3 独立产生 e。
package main

import "fmt"

const n = 3

// tick 本地事件：只把自己的分量加一。
func tick(v []int, self int) {
	v[self]++
}

// send 发消息：把当前向量拷贝一份随消息带走。
func send(v []int) []int {
	out := make([]int, n)
	copy(out, v)
	return out
}

// recv 收消息：逐分量取 max，再把自己的分量加一。
func recv(v, msg []int, self int) {
	for i := range v {
		if msg[i] > v[i] {
			v[i] = msg[i]
		}
	}
	v[self]++
}

// happensBefore：a 每个分量都 ≤ b，且至少一个分量严格小 → a 因果先于 b。
func happensBefore(a, b []int) bool {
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

// concurrent：两个方向都不成立 → 并发。
func concurrent(a, b []int) bool {
	return !happensBefore(a, b) && !happensBefore(b, a)
}

func main() {
	// 三条进程线，各自起始 [0,0,0]
	p1, p2, p3 := []int{0, 0, 0}, []int{0, 0, 0}, []int{0, 0, 0}

	tick(p1, 0)             // a
	tick(p1, 0)             // b
	a := []int{1, 0, 0}     // a 的时刻快照（b 之前）
	b := send(p1)           // b 的时刻快照 = [2,0,0]
	msg := send(p1)         // b 把 [2,0,0] 发给 p2
	recv(p2, msg, 1)        // c
	c := send(p2)           // c = [2,1,0]
	tick(p2, 1)             // d
	d := send(p2)           // d = [2,2,0]
	tick(p3, 2)             // e
	e := send(p3)           // e = [0,0,1]

	fmt.Println("== 事件向量 ==")
	fmt.Printf("a=%v  b=%v  c=%v  d=%v  e=%v\n", a, b, c, d, e)

	fmt.Println("== 比较结果 ==")
	fmt.Printf("b→c 因果(a→b 成立): %v\n", happensBefore(b, c))
	fmt.Printf("a∥e 并发: %v\n", concurrent(a, e))
	fmt.Printf("d∥e 并发: %v\n", concurrent(d, e))
	fmt.Printf("c→d 因果: %v\n", happensBefore(c, d))
	fmt.Printf("d→c 反向因果: %v\n", happensBefore(d, c))

	fmt.Println("== 手算断言（期望全 true）==")
	fmt.Printf("a→b: %v ; b→c: %v ; a∥e: %v ; d∥e: %v ; d→c=false: %v\n",
		happensBefore(a, b), happensBefore(b, c), concurrent(a, e), concurrent(d, e), !happensBefore(d, c))
}
