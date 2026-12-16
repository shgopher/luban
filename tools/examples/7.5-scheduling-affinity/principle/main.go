// 教学版调度器：把「过滤 + 打分」两段式写成能跑的账本。
// 固定输入，无随机数；所有数字可在纸上按正文公式手算。
package main

import (
	"fmt"
	"math"
)

type node struct {
	name            string
	cpuMilli, memMi int // allocatable
	reqCPU, reqMem  int // 已预留（requests 之和）
	labels          map[string]string
	taints          map[string]string // key -> effect
}

// canFit：过滤阶段只看 requests，不看 limits。
func canFit(n node, reqCPU, reqMem int, selector map[string]string, tolerations map[string]bool) (bool, string) {
	if n.cpuMilli-n.reqCPU < reqCPU {
		return false, "Insufficient cpu"
	}
	if n.memMi-n.reqMem < reqMem {
		return false, "Insufficient memory"
	}
	for k, v := range selector {
		if n.labels[k] != v {
			return false, "nodeSelector mismatch"
		}
	}
	for k, effect := range n.taints {
		if effect == "NoSchedule" && !tolerations[k] {
			return false, "untolerated taint " + k
		}
	}
	return true, ""
}

// score：教学版两个默认优先级函数，不做 K8s 的 int64 截断。
// LeastRequested = (CPU 空闲率 + 内存空闲率)/2 × 10
// Balanced = 10 − avg((使用率 − 平均使用率)^2) × 10
func score(n node) (least, balanced float64) {
	cpuUse := float64(n.reqCPU) / float64(n.cpuMilli)
	memUse := float64(n.reqMem) / float64(n.memMi)
	least = ((1-cpuUse) + (1-memUse)) / 2 * 10
	mean := (cpuUse + memUse) / 2
	variance := (math.Pow(cpuUse-mean, 2) + math.Pow(memUse-mean, 2)) / 2
	balanced = 10 - variance*10
	return
}

func main() {
	// 账 1：requests 8C 在 4C 节点上永远放不下；改 limits 不参与过滤。
	n4 := node{name: "node-4c", cpuMilli: 4000, memMi: 8192, labels: map[string]string{}, taints: map[string]string{}}
	ok1, why1 := canFit(n4, 8000, 100, nil, nil)
	fmt.Printf("账1 requests=8000m limits=100m → fit=%v reason=%s\n", ok1, why1)
	ok1b, _ := canFit(n4, 1000, 100, nil, nil)
	fmt.Printf("账1 requests=1000m → fit=%v（同一节点，只看 requests）\n", ok1b)

	// 账 2：两个节点平均空闲率都是 50%，Least 打平，Balanced 分胜负。
	a := node{name: "node-A", cpuMilli: 1000, memMi: 1000, reqCPU: 500, reqMem: 500, labels: map[string]string{}, taints: map[string]string{}}
	b := node{name: "node-B", cpuMilli: 1000, memMi: 1000, reqCPU: 900, reqMem: 100, labels: map[string]string{}, taints: map[string]string{}}
	la, ba := score(a)
	lb, bb := score(b)
	fmt.Printf("账2 A(50%%/50%%) least=%.1f balanced=%.1f\n", la, ba)
	fmt.Printf("账2 B(90%%/10%%) least=%.1f balanced=%.1f → 选 A\n", lb, bb)

	// 账 3：required podAntiAffinity + 5 副本 / 3 节点 → 2 个 Pending。
	nodes3 := []string{"n1", "n2", "n3"}
	placed := 0
	for i := 1; i <= 5; i++ {
		if placed < len(nodes3) {
			placed++
		}
	}
	fmt.Printf("账3 5 副本 / 3 节点 required anti-affinity → placed=%d pending=%d\n", placed, 5-placed)

	// 账 4：topologySpread maxSkew=1 / 3 个 AZ / 4 副本 → 2:1:1。
	zones := []string{"az-a", "az-b", "az-c"}
	dist := map[string]int{}
	for i := 0; i < 4; i++ {
		best := zones[0]
		for _, z := range zones {
			if dist[z] < dist[best] {
				best = z
			}
		}
		dist[best]++
	}
	skew := dist[zones[0]] - dist[zones[2]]
	fmt.Printf("账4 maxSkew=1 4 副本/3 AZ → %s=%d %s=%d %s=%d skew=%d\n",
		zones[0], dist[zones[0]], zones[1], dist[zones[1]], zones[2], dist[zones[2]], skew)

	// 账 5：NoSchedule 挡新 Pod； tolerate 后放行。
	gpu := node{name: "gpu-1", cpuMilli: 4000, memMi: 8192, labels: map[string]string{"gpu": "true"}, taints: map[string]string{"nvidia.com/gpu": "NoSchedule"}}
	_, whyNo := canFit(gpu, 100, 100, nil, nil)
	okTol, _ := canFit(gpu, 100, 100, nil, map[string]bool{"nvidia.com/gpu": true})
	noExec := gpu.taints["node.kubernetes.io/unreachable"] == "NoExecute"
	fmt.Printf("账5 无容忍 → %s；有容忍 → fit=%v\n", whyNo, okTol)
	fmt.Printf("账5 NoExecute 未在 taints 表中 → hasNoExecute=%v（默认容忍 300 秒后控制器打上）\n", noExec)

	// 账 6：抢占只写 nominatedNodeName，下个周期才绑定。
	nominated, bound := "node-1", ""
	fmt.Printf("账6 抢占后 nominatedNodeName=%s bound=%q（牺牲者 30 秒优雅退出，下个周期才绑定）\n", nominated, bound)
}
