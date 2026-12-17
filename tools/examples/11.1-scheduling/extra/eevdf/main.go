package main

import "fmt"

type task struct {
	name     string
	weight   int64
	vruntime int64 // 单位：纳秒
}

func main() {
	tasks := []task{{"A", 1024, 0}, {"B", 2048, 0}, {"C", 512, 0}}
	const sliceNs int64 = 1_000_000
	fmt.Println("step picked deadline_ns vruntime_A vruntime_B vruntime_C avg_ns")
	for step := 1; step <= 6; step++ {
		var avg int64
		for _, t := range tasks {
			avg += t.vruntime
		}
		avg /= int64(len(tasks))
		pick, bestDeadline := -1, int64(0)
		for i, t := range tasks {
			if t.vruntime > avg { // 简化：落后于平均虚拟时间的任务暂不合格
				continue
			}
			deadline := t.vruntime + sliceNs*1024/t.weight
			if pick == -1 || deadline < bestDeadline {
				pick, bestDeadline = i, deadline
			}
		}
		tasks[pick].vruntime += sliceNs * 1024 / tasks[pick].weight
		fmt.Printf("%d %s %d %d %d %d %d\n", step, tasks[pick].name, bestDeadline,
			tasks[0].vruntime, tasks[1].vruntime, tasks[2].vruntime, avg)
	}
}
