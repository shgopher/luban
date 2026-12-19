// 61.3 原理版：DAG 关键路径 + 按最长剩余链优先的列表调度
// 运行：cd principle && GO111MODULE=off go run main.go
package main

import (
	"fmt"
	"sort"
)

type Task struct {
	id   string
	name string
	dur  int
	deps []string
}

var tasks = []Task{
	{"1", "取数", 2, nil},
	{"2", "清洗订单", 6, []string{"1"}},
	{"3", "清洗退款", 4, []string{"1"}},
	{"4", "关联维表", 5, []string{"2", "3"}},
	{"5", "聚合-华北", 2, []string{"4"}},
	{"6", "聚合-华东", 2, []string{"4"}},
	{"7", "聚合-华南", 2, []string{"4"}},
	{"8", "聚合-西南", 2, []string{"4"}},
	{"9", "合并汇总", 3, []string{"5", "6", "7", "8"}},
	{"10", "导出报表", 2, []string{"9"}},
}

func main() {
	byID := map[string]Task{}
	for _, t := range tasks {
		byID[t.id] = t
	}
	// rank[t] = 从 t 出发到终点、包含 t 自身的最长链长度
	rank := map[string]int{}
	var longest func(string) int
	longest = func(id string) int {
		if v, ok := rank[id]; ok {
			return v
		}
		next := 0
		for _, t := range tasks {
			for _, d := range t.deps {
				if d == id && longest(t.id) > next {
					next = longest(t.id)
				}
			}
		}
		rank[id] = byID[id].dur + next
		return rank[id]
	}
	for _, t := range tasks {
		longest(t.id)
	}
	start := tasks[0].id
	for _, t := range tasks {
		if rank[t.id] > rank[start] {
			start = t.id
		}
	}
	path, cur := []string{}, start
	for cur != "" {
		path = append(path, cur)
		next := ""
		for _, t := range tasks {
			for _, d := range t.deps {
				if d == cur && (next == "" || rank[t.id] > rank[next]) {
					next = t.id
				}
			}
		}
		if next != "" && rank[next] != rank[cur]-byID[cur].dur {
			next = ""
		}
		cur = next
	}
	fmt.Printf("关键路径长度=%d 路径=%v\n", rank[start], path)

	for _, p := range []int{1, 2, 4, 8} {
		makespan, trace := schedule(tasks, p, rank)
		fmt.Printf("并行度=%-2d makespan=%-2d 相对关键路径=%.2fx\n", p, makespan, float64(makespan)/float64(rank[start]))
		if p == 4 {
			for _, line := range trace {
				fmt.Println("  " + line)
			}
		}
	}
}

// 列表调度：按「到终点最长链」从大到小排任务，依次塞给最早空闲的槽位
func schedule(tasks []Task, workers int, rank map[string]int) (int, []string) {
	order := append([]Task(nil), tasks...)
	sort.Slice(order, func(i, j int) bool {
		if rank[order[i].id] != rank[order[j].id] {
			return rank[order[i].id] > rank[order[j].id]
		}
		return order[i].id < order[j].id
	})
	end := map[string]int{}
	free := make([]int, workers)
	var trace []string
	makespan := 0
	for _, t := range order {
		w := 0
		for i := 1; i < workers; i++ {
			if free[i] < free[w] {
				w = i
			}
		}
		begin := free[w]
		for _, d := range t.deps {
			if end[d] > begin {
				begin = end[d]
			}
		}
		end[t.id] = begin + t.dur
		free[w] = end[t.id]
		if end[t.id] > makespan {
			makespan = end[t.id]
		}
		trace = append(trace, fmt.Sprintf("槽位%d 任务%-2s %s %2d→%2d", w+1, t.id, t.name, begin, end[t.id]))
	}
	return makespan, trace
}
