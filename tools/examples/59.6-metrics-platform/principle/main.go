package main

import (
	"fmt"
	"sort"
)

const (
	TESTERS       = 4   // 4 名测试，每人一次只做 1 个任务
	TASKS_PER_REQ = 4   // 每个需求拆成 4 个测试任务
	TASK_DAYS     = 1.0 // 每个任务执行 1 天
	REQ_PER_WEEK  = 6   // 每周一早上集中进入 6 个待测需求
	WEEKS         = 50
)

func main() {
	free := make([]float64, TESTERS) // 每个测试位下次空闲的时刻（天）
	var cards, tasks []float64

	for w := 0; w < WEEKS; w++ {
		arrive := float64(w) * 7 // 周一早上 6 个需求一起进入「待测试」
		for r := 0; r < REQ_PER_WEEK; r++ {
			last := 0.0
			for t := 0; t < TASKS_PER_REQ; t++ {
				k := 0 // 找最早空闲的测试位
				for i := 1; i < TESTERS; i++ {
					if free[i] < free[k] {
						k = i
					}
				}
				start := free[k]
				if start < arrive {
					start = arrive
				}
				free[k] = start + TASK_DAYS
				tasks = append(tasks, TASK_DAYS)
				if free[k] > last {
					last = free[k]
				}
			}
			cards = append(cards, last-arrive) // 待测试 → 待发布，含排队
		}
	}

	cardAvg, taskAvg := avg(cards), avg(tasks)
	sort.Float64s(cards)
	p50 := (cards[len(cards)/2-1] + cards[len(cards)/2]) / 2
	fmt.Printf("口径 A（需求卡片 待测试 → 待发布）：均值 %.1f 天（P50 %.1f）\n", cardAvg, p50)
	fmt.Printf("口径 B（单个测试任务执行时长）    ：均值 %.1f 天\n", taskAvg)
	fmt.Printf("两口径差 %.1f 天；卡片口径里 %.0f%% 的时间在排队，没人在测\n",
		cardAvg-taskAvg, (1-taskAvg/cardAvg)*100)
	fmt.Println("同一份数据、同一周，两个平台各报一个数 —— 谁都没说谎")
}

func avg(xs []float64) float64 {
	s := 0.0
	for _, x := range xs {
		s += x
	}
	return s / float64(len(xs))
}
