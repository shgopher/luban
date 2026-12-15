package main

import "fmt"

type node struct{ name, zone string; cpu, mem int }
type task struct{ name, zone string; cpu, mem int }

func run(nodes []node, tasks []task, stopAfter int) {
	ns := append([]node(nil), nodes...)
	placed, rejected := 0, 0
	for i, t := range tasks {
		if i >= stopAfter { // 调度器停摆时，后面的任务只能挂着
			fmt.Printf("%s pending (scheduler stopped)\n", t.name)
			continue
		}
		feasible := []int{}
		for j, n := range ns {
			if t.cpu <= n.cpu && t.mem <= n.mem && (t.zone == "*" || t.zone == n.zone) {
				feasible = append(feasible, j)
			}
		}
		if len(feasible) == 0 {
			fmt.Printf("%s need(%d,%d,%s) feasible=- REJECT\n", t.name, t.cpu, t.mem, t.zone)
			rejected++
			continue
		}
		best := feasible[0]
		names := ns[best].name
		for _, j := range feasible[1:] { // 打分：放完后剩余最少的机器胜出，并列取先出现的
			names += "," + ns[j].name
			if (ns[j].cpu-t.cpu+ns[j].mem-t.mem) < (ns[best].cpu-t.cpu+ns[best].mem-t.mem) { best = j }
		}
		ns[best].cpu -= t.cpu; ns[best].mem -= t.mem; placed++
		fmt.Printf("%s need(%d,%d,%s) feasible=%s bind=%s free=%s(%d,%d)\n",
			t.name, t.cpu, t.mem, t.zone, names, ns[best].name, ns[best].name, ns[best].cpu, ns[best].mem)
	}
	fmt.Printf("placed=%d rejected=%d conflicts=0\n", placed, rejected)
}

func main() {
	nodes := []node{{"n1", "a", 8, 16}, {"n2", "b", 8, 16}, {"n3", "a", 4, 8}}
	tasks := []task{{"t1", "*", 2, 4}, {"t2", "a", 4, 8}, {"t3", "*", 3, 6},
		{"t4", "b", 2, 4}, {"t5", "a", 1, 2}, {"t6", "*", 1, 2}}
	run(nodes, tasks, 99)
	fmt.Println("--- scheduler stopped after t4 ---")
	run(nodes, tasks, 4)
}
