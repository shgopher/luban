package main

import (
	"fmt"
	"sort"
	"strings"
)

// 节点是一台机器扣掉系统预留后剩下的可分配资源。
// cpu 用毫核，mem 用 MiB，gpu 用整数个；这就是“可分配向量”。
type Node struct {
	name   string
	cpu    int
	mem    int
	gpu    int
	labels string
}

// 任务是调度器看到的一份请求：请求值用于占位，约束决定能去哪里。
type Task struct {
	name      string
	tenant    string
	cpu       int
	mem       int
	gpu       int
	needGPU   bool
	avoidGPU  bool
	arrival   int
}

func nodes() []Node {
	return []Node{
		{name: "N1", cpu: 4000, mem: 8192, gpu: 0, labels: "general"},
		{name: "N2", cpu: 2000, mem: 4096, gpu: 0, labels: "general"},
		{name: "N3", cpu: 2000, mem: 4096, gpu: 0, labels: "general"},
		{name: "N4", cpu: 4000, mem: 8192, gpu: 1, labels: "gpu"},
	}
}

func tasks() []Task {
	return []Task{
		{name: "A1", tenant: "A", cpu: 1000, mem: 2048, arrival: 0},
		{name: "A2", tenant: "A", cpu: 1000, mem: 2048, arrival: 1},
		{name: "A3", tenant: "A", cpu: 1000, mem: 2048, arrival: 2},
		{name: "A4", tenant: "A", cpu: 3000, mem: 6144, avoidGPU: true, arrival: 3},
		{name: "B1", tenant: "B", cpu: 1500, mem: 3072, gpu: 1, needGPU: true, arrival: 4},
		{name: "B2", tenant: "B", cpu: 500, mem: 1024, arrival: 5},
	}
}

func ordering(mode string) []Task {
	all := tasks()
	if mode == "arrival" {
		return all
	}
	if mode == "shape" {
		out := append([]Task(nil), all...)
		sort.SliceStable(out, func(i, j int) bool { return out[i].cpu > out[j].cpu })
		return out
	}
	var a, b []Task
	for _, t := range all {
		if t.tenant == "A" {
			a = append(a, t)
		} else {
			b = append(b, t)
		}
	}
	out := []Task{}
	for i := 0; i < len(a) || i < len(b); i++ {
		if i < len(a) {
			out = append(out, a[i])
		}
		if i < len(b) {
			out = append(out, b[i])
		}
	}
	return out
}

func run(mode string) {
	ns := nodes()
	ordered := ordering(mode)
	names := make([]string, 0, len(ordered))
	for _, t := range ordered {
		names = append(names, t.name)
	}
	fmt.Printf("mode=%s order=%s\n", mode, strings.Join(names, ","))

	placedCPU, tenantCPU := 0, map[string]int{"A": 0, "B": 0}
	placed, violations, maxDelay := 0, 0, 0
	for pos, t := range ordered {
		hit := -1
		for i := range ns {
			n := &ns[i]
			if t.needGPU && !strings.Contains(n.labels, "gpu") {
				continue
			}
			// arrival 策略故意漏检“避开 GPU 节点”，用来展示约束漏检的代价。
			if mode != "arrival" && t.avoidGPU && strings.Contains(n.labels, "gpu") {
				continue
			}
			if n.cpu >= t.cpu && n.mem >= t.mem && n.gpu >= t.gpu {
				hit = i
				break
			}
		}
		if hit < 0 {
			reason := "gpu-node-cpu-short"
			if mode == "fair" {
				reason = "no-eligible-node"
			}
			fmt.Printf("  %s -> PENDING reason=%s\n", t.name, reason)
			continue
		}
		n := &ns[hit]
		n.cpu -= t.cpu
		n.mem -= t.mem
		n.gpu -= t.gpu
		placed++
		placedCPU += t.cpu
		tenantCPU[t.tenant] += t.cpu
		if t.avoidGPU && strings.Contains(n.labels, "gpu") {
			violations++
		}
		d := pos - t.arrival
		if d < 0 {
			d = -d
		}
		if d > maxDelay {
			maxDelay = d
		}
		fmt.Printf("  %s -> %s free_cpu=%dm free_mem=%dMiB free_gpu=%d\n",
			t.name, n.name, n.cpu, n.mem, n.gpu)
	}
	fmt.Printf("  placed=%d/6 cpu=%d/12000m util=%.1f%% tenantA=%dm tenantB=%dm violation=%d maxDelay=%d\n",
		placed, placedCPU, float64(placedCPU)*100/12000, tenantCPU["A"], tenantCPU["B"], violations, maxDelay)
}

func main() {
	for _, mode := range []string{"arrival", "shape", "fair"} {
		run(mode)
	}
}
