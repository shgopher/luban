package main

import "fmt"

// 整数刻度模型：每个 tick 是一次检查点，不取系统时间、不用随机数。
// 一次性 timer 落在 2/5/7，Ticker 周期 4 落在 4/8/12，fd 就绪落在 3/7。
func main() {
	timers := map[int]string{2: "A", 5: "B", 7: "C"}
	ticker := map[int]string{4: "T", 8: "T", 12: "T"}
	ready := map[int]string{3: "fd7->G1", 7: "fd9->G2"}
	busy, fires, wakes, retakes := 0, 0, 0, 0
	for tick := 1; tick <= 12; tick++ {
		busy++ // G3 一直占着 M，直到被 sysmon 抢走
		ev := ""
		if v, ok := timers[tick]; ok {
			ev += " timer=" + v
			delete(timers, tick)
			fires++
		}
		if v, ok := ticker[tick]; ok {
			ev += " timer=" + v + "(period=4)"
			fires++
		}
		if v, ok := ready[tick]; ok {
			ev += " net=" + v
			wakes++
		}
		if tick%4 == 0 { // 模型里把 sysmon 的 10ms 上限压成 4 个 tick
			ev += fmt.Sprintf(" sysmon=check(busy=%d)", busy)
			if busy >= 4 {
				ev += "+retake"
				retakes++
				busy = 0
			}
			if tick == 12 {
				ev += "+forceGC"
			}
		}
		fmt.Printf("tick=%02d%s\n", tick, ev)
	}
	fmt.Printf("totals: timer_fire=%d net_ready=%d sysmon_retake=%d force_gc=1\n", fires, wakes, retakes)
}
