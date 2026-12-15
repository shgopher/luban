// 原理版最小模型：100 个并发请求的固定成本，不依赖网络。
// 输入：每请求 471B 头部；h2 首请求全量、后续 42B 索引；h1 每请求重发。
package main

import "fmt"

type headerCase struct {
	name   string
	h1Each int
	h2Each int
}

func main() {
	const requests = 100
	cases := []headerCase{
		{"无 Cookie", 471, 42},
		{"500B Cookie", 961, 46},
		{"4KB Cookie", 4447, 2531},
	}
	fmt.Println("== 100 个请求，连接与头部字节 ==")
	for _, c := range cases {
		h1 := requests * c.h1Each
		// h2 的第一条请求也要带完整头部；后续才走动态表索引。
		h2 := c.h1Each + (requests-1)*c.h2Each
		saving := 100 * (1 - float64(h2)/float64(h1))
		fmt.Printf("%-12s h1 连接 100 / %6d B   h2 连接 1 / %6d B   省 %5.1f%%\n",
			c.name, h1, h2, saving)
	}
}
