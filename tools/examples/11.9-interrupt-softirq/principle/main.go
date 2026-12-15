package main

import "fmt"

// 上半部关中断窗口：到达时刻落在窗口内的中断会被丢掉。
func window(handlerTicks int, arrivals []int) (dropped, delivered int) {
	for _, at := range arrivals {
		if at < handlerTicks {
			dropped++
		} else {
			delivered++
		}
	}
	return
}

// 同一批包：一根线程要排队 N 轮；M 路并行时除不尽就多算一轮。
func rounds(packets, workers int) int { return (packets + workers - 1) / workers }

func permille(part, total uint64) uint64 { return part * 1000 / total }

func main() {
	dropped, delivered := window(6, []int{2, 4, 7})
	fmt.Printf("窗口账：关中断 6 拍，到达 2/4/7 → 丢 %d 个、接起 %d 个\n", dropped, delivered)

	single, spread := rounds(12, 1), rounds(12, 4)
	fmt.Printf("分摊账：12 个包，1 路 %d 轮，4 路 %d 轮，少等 %d 轮\n", single, spread, single-spread)

	// /proc/stat 前八列两次读数：user nice system idle iowait irq softirq steal
	before := [...]uint64{1000, 100, 50, 5000, 200, 10, 20, 0}
	after := [...]uint64{1100, 110, 70, 5310, 205, 15, 70, 0}
	var total, busy uint64
	for i := range before {
		d := after[i] - before[i]
		total += d
		if i != 3 && i != 4 { // idle 与 iowait 都不是 CPU 在干活
			busy += d
		}
	}
	fmt.Printf("时间账：总增量 %d 拍，忙 %d 拍，使用率 %d‰，si 占 %d‰，wa 占 %d‰\n",
		total, busy, permille(busy, total), permille(after[6]-before[6], total), permille(after[4]-before[4], total))
}
