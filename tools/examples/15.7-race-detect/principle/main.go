// 15.7 原理版：用两个 goroutine 的向量时钟，手算一次「竞争」和一次「有边」。
//
// 规则只有两条：
//  1. 同一 goroutine 每走一步，就把自己的时钟 +1；
//  2. 发生同步（这里是 channel 接收）时，把发送方的时钟逐位取最大值合并进来。
// 两次访问同一变量：若 A 的时钟 ≤ B 的时钟，说明 A happens before B，安全；
// 两边互不包含，说明没有先后关系，只要有一次是写，就是数据竞争。
package main

import "fmt"

type clock [2]int // clock[i] = 本 goroutine 已知的第 i 个 goroutine 走了多少步

func tick(c *clock, g int) { c[g]++ }

func happensBefore(a, b clock) bool {
	return a[0] <= b[0] && a[1] <= b[1] && a != b
}

func main() {
	// 场景一：G1 写 x，G2 读 x，两次访问之间没有任何同步
	g1, g2 := clock{0, 0}, clock{0, 0}
	tick(&g1, 0)
	write := g1 // G1 写完 x 的时钟 [1 0]
	tick(&g2, 1)
	read := g2 // G2 读 x 的时钟 [0 1]
	hb := happensBefore(write, read) || happensBefore(read, write)
	fmt.Printf("no-edge   write=%v read=%v happens-before=%v race=%v\n", write, read, hb, !hb)

	// 场景二：G1 写完 x 后通过 channel 发信号，G2 收到后再读 x
	g1, g2 = clock{0, 0}, clock{0, 0}
	tick(&g1, 0)
	write = g1 // [1 0]
	tick(&g1, 0)
	send := g1 // [2 0]：发送时 G1 已经走了 2 步
	g2 = send  // 接收时把发送方的时钟逐位取最大合并进来
	tick(&g2, 1)
	tick(&g2, 1)
	read = g2 // [2 2]
	hb = happensBefore(write, read) || happensBefore(read, write)
	fmt.Printf("chan-edge write=%v read=%v happens-before=%v race=%v\n", write, read, hb, !hb)
}