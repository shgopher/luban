// 多数派判定：alive >= ⌈(N+1)/2⌉。仲裁者只计入 alive，不存数据。
package main

import "fmt"

func need(n int) int             { return n/2 + 1 } // ⌈(N+1)/2⌉ 的整数写法
func canWrite(n, alive int) bool { return alive >= need(n) }

func main() {
	fmt.Println("节点数  可用节点  需要票数  能否写")
	for _, c := range [][2]int{{2, 1}, {2, 2}, {3, 1}, {3, 2}, {5, 2}, {5, 3}} {
		n, alive := c[0], c[1]
		fmt.Printf("%4d %8d %8d %8t\n", n, alive, need(n), canWrite(n, alive))
	}
	fmt.Println("\n仲裁者场景：2 节点各得 1 票 → 都否；加 1 个只投票的见证者 → 2 票可写")
}
