// 8 个槽位、200 个时间片：高优到达 192 次，低优任务每个要连续跑 10 片。
// 抢占版在高优到达的那一拍，把轮到的低优清零重跑；不抢占版让高优等一拍。
package main

import "fmt"

const (
	slots   = 8
	ticks   = 200
	jobCost = 10
)

type lowJob struct{ used int }

func simulate(preempt bool) (served, waited, killed, lowDone, discarded int) {
	var lows [slots]lowJob
	for t := 0; t < ticks; t++ {
		highArrived := t%25 != 24 // 200 拍里 8 拍没有高优，共 192 次到达
		if highArrived {
			if preempt {
				victim := t % slots
				discarded += lows[victim].used
				lows[victim] = lowJob{} // 被踢掉：进度归零，稍后从头跑
				killed++
				served++
			} else {
				waited++
			}
		}
		for i := range lows {
			lows[i].used++
			if lows[i].used == jobCost {
				lowDone++
				lows[i] = lowJob{}
			}
		}
	}
	return
}

func main() {
	for _, mode := range []struct {
		name    string
		preempt bool
	}{{"none", false}, {"preempt", true}} {
		s, w, k, d, lost := simulate(mode.preempt)
		fmt.Printf("strategy=%-7s high_served=%d/%d high_wait=%d preempted=%d low_done=%d discarded_ticks=%d\n",
			mode.name, s, 192, w, k, d, lost)
	}
	fmt.Println("cost: 1 preempt = 1 high done + discarded low progress; 1 wait = 1 high delayed")
}
