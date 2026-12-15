// 7.1 原理版：把「水平触发 vs 边沿触发」和「无变化不写」缩成可手算的账。
// 不用 Kubernetes、不用随机数：丢了哪几个事件写死，两端输出逐字可复现。
package main

import "fmt"

const desired = 3

// 只认「现在差多少」：事件只是提醒，丢了下一轮照样补。
func level(actual int) (next, action int) {
	if actual < desired {
		return actual + 1, 1
	}
	return actual, 0
}

// 只认「刚才发生了什么」：事件丢了，且没有下一轮对账补发。
func edge(actual, tick int, lost map[int]bool, q *[]int) (next, action int) {
	if len(*q) == 0 {
		return actual, 0
	}
	ev := (*q)[0]
	*q = (*q)[1:]
	if lost[tick] {
		return actual, 0
	}
	actual += ev
	if actual < desired {
		*q = append(*q, 1) // 做完这一步才会产生「再加一个」的下一个事件
	}
	return actual, 1
}

func main() {
	// 用户写了 replicas: 3；现实从 0 开始，需要三次 create。
	// 边沿触发只在「上一个动作完成」时才产生下一个事件；第 2 个在 watch 断线时丢了。
	lost := map[int]bool{2: true}
	q := []int{1}
	lActual, eActual := 0, 0
	fmt.Println("账1 期望 3 副本，第 2 个事件丢失（tick 从 1 开始）")
	fmt.Println("tick  level.actual  level.action  edge.actual  edge.action")
	for t := 1; t <= 5; t++ {
		la, lac := level(lActual)
		ea, eac := edge(eActual, t, lost, &q)
		fmt.Printf("%4d  %12d  %12d  %11d  %12d\n", t, la, lac, ea, eac)
		lActual, eActual = la, ea
	}
	fmt.Printf("结论：水平触发到 %d，边沿触发停在 %d（丢了第 2 个事件就没人再提醒）\n\n", lActual, eActual)

	// 账2：调谐循环每轮都写 status vs 先比较再写。
	const ticks = 60
	alwaysWrite, compareFirst := 0, 0
	actual := 0
	for t := 1; t <= ticks; t++ {
		alwaysWrite++
		if actual != desired {
			compareFirst++
			actual, _ = level(actual)
		}
	}
	fmt.Println("账2 60 个 tick，3 个副本，达到期望后不再变化")
	fmt.Printf("每轮都写 status: %d 次写\n", alwaysWrite)
	fmt.Printf("先比较再写:      %d 次写\n", compareFirst)
	fmt.Printf("若 1000 个对象都这样: %d 次写/s + %d 个 watch 事件/s\n", alwaysWrite*1000, alwaysWrite*1000)
}
