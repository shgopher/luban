// 17.4 原理版：PACELC 的 else 分支账本。
// 输入是固定的 RTT（毫秒），不联网、不取时间、不用随机数；
// commitMS 按「并行发给所有远端副本，等到第 q-1 个应答」算提交延迟。
package main

import (
	"fmt"
	"sort"
)

type placement struct {
	name string
	rtts []float64 // leader 之外每个副本到 leader 的 RTT，单位 ms
	q    int       // 写提交需要的总票数，leader 自己算一票
}

func commitMS(rtts []float64, q int) float64 {
	need := q - 1 // 还差几张远端票
	if need <= 0 {
		return 0
	}
	if need > len(rtts) {
		return -1 // 凑不齐多数派
	}
	xs := append([]float64(nil), rtts...)
	sort.Float64s(xs)
	return xs[need-1] // 并行发送时，第 need 近的应答决定提交时刻
}

func main() {
	cases := []placement{
		{"单 AZ 三副本", []float64{0.5, 0.5}, 2},
		{"同城三 AZ", []float64{1, 1}, 2},
		{"两地三中心 2+1 q=2", []float64{0.5, 30}, 2},
		{"两地三中心 2+1 q=3", []float64{0.5, 30}, 3},
		{"三地五副本 2+2+1", []float64{0.5, 30, 30, 40}, 3},
		{"全球五副本 2+2+1", []float64{0.5, 80, 80, 200}, 3},
	}
	fmt.Println("=== 多数派提交延迟（并行发送，取第 q-1 近；单位 ms） ===")
	for _, c := range cases {
		fmt.Printf("%-22s q=%d  需远端票=%d  提交=%.1f ms\n", c.name, c.q, c.q-1, commitMS(c.rtts, c.q))
	}
	fmt.Println("\n=== EL：从库落后造成的陈旧窗口（上界 = 落后时长） ===")
	for _, lag := range []float64{5, 100, 1000} {
		fmt.Printf("从库落后 %.0f ms → 本地读可能读到 %.0f ms 前的旧值\n", lag, lag)
	}
}
