package main

import "fmt"

// 教学用权重：只为把「同样跑 1ms，虚拟时间涨多少」算清楚。
// 真实内核按 nice 查权重表，本程序不冒充内核表。
type task struct {
	name     string
	weight   int
	vruntime int64 // 单位：纳秒
}

func main() {
	tasks := []task{
		{name: "A", weight: 1024, vruntime: 0},
		{name: "B", weight: 2048, vruntime: 0},
		{name: "C", weight: 512, vruntime: 0},
	}
	const sliceNs int64 = 1_000_000 // 每个任务本次获得 1ms CPU

	fmt.Println("step picked delta_vruntime_ns vruntime_A vruntime_B vruntime_C")
	for step := 1; step <= 6; step++ {
		// 三任务直接线性取最小；内核用红黑树缓存最左节点，这里摊开便于手算。
		pick := 0
		for i := 1; i < len(tasks); i++ {
			if tasks[i].vruntime < tasks[pick].vruntime {
				pick = i
			}
		}
		delta := sliceNs * 1024 / int64(tasks[pick].weight)
		tasks[pick].vruntime += delta
		fmt.Printf("%d %s %d %d %d %d\n",
			step, tasks[pick].name, delta,
			tasks[0].vruntime, tasks[1].vruntime, tasks[2].vruntime)
	}
}
