package main

import "fmt"

type event struct{ et, arr int } // 秒，从 10:00:00 起算
var events = []event{            // 按到达顺序排列，et 故意与到达顺序错开
	{10, 12}, {25, 28}, {65, 70}, {40, 85}, {130, 132},
	{55, 140}, {190, 195}, {100, 200}, {250, 255}, {5, 260},
}

func win(t int) int { return t / 60 * 60 } // 1 分钟窗口的起点

// run 按到达顺序收事件：delay 秒是水位线愿意等的乱序时间
func run(delay int) (cnt map[int]int, dropped int) {
	cnt, closed, maxET := map[int]int{}, map[int]bool{}, -1
	for _, e := range events {
		w := win(e.et)
		if closed[w] { // 窗口已关，迟到即丢
			dropped++
			continue
		}
		cnt[w]++
		if e.et > maxET {
			maxET = e.et
		}
		for s := 0; s < 300; s += 60 { // 关掉终点 <= 水位线的窗口
			if !closed[s] && s+60 <= maxET-delay {
				closed[s] = true
			}
		}
	}
	return
}

func main() {
	truth, _ := run(999) // 等得足够久：一条都不丢，等于事后的真实分布
	proc := map[int]int{}
	for _, e := range events {
		proc[win(e.arr)]++
	}
	c30, d30 := run(30)
	c300, d300 := run(300)
	fmt.Println("window true proc et30 et300")
	for s := 0; s < 300; s += 60 {
		fmt.Printf("10:%02d  %4d %4d %4d %4d\n", s/60, truth[s], proc[s], c30[s], c300[s])
	}
	fmt.Printf("dropped: et30=%d et300=%d\n", d30, d300)
}
