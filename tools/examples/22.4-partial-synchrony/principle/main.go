// 原理版：GST 何时到来决定共识何时能推进；超时是否错开决定 GST 后的收敛轮数。
// 只依赖标准库，go run main.go 即可；没有网络、没有数据库、没有随机数。
package main

import "fmt"

const window = 200 // 观察窗口：只观察前 200 步

// decideStep 返回在观察窗口内的决定步数；ok=false 表示窗口内 GST 没来，没决定。
func decideStep(gst int) (step int, ok bool) {
	if gst > window {
		return 0, false
	}
	// 理想化：GST 一到，消息延迟已有界，一轮就能决定，所以收敛开销取 0。
	return gst, true
}

func main() {
	fmt.Println("=== 决定时刻 vs GST（观察窗口 200 步，GST 后收敛开销 0 步）===")
	for _, gst := range []int{0, 50, 150, 250} {
		step, ok := decideStep(gst)
		if !ok {
			fmt.Printf("GST=%3d（超出观察窗口）          观察窗口内未决定\n", gst)
			continue
		}
		fmt.Printf("GST=%3d（第 %d 步起延迟有界）  决定步=%3d\n", gst, gst, step)
	}

	fmt.Println()
	fmt.Println("=== 超时是否错开（三个候选者，首轮）===")
	fmt.Println("固定超时 150/150/150：同时超时 3 个 => 选票分裂，空转 1 轮")
	firstWake := firstTimeout([]int{150, 220, 280})
	fmt.Printf("随机超时 150/220/280：最早醒来 n%d（%dms）=> 1 轮选出 leader\n",
		firstWake+1, []int{150, 220, 280}[firstWake])
}

// firstTimeout 返回最早超时的节点下标。并列时返回 -1，表示同时超时。
func firstTimeout(timeouts []int) int {
	best, idx := timeouts[0], 0
	for i, t := range timeouts[1:] {
		if t < best {
			best, idx = t, i+1
		} else if t == best {
			return -1
		}
	}
	return idx
}
