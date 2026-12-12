package main

import (
	"fmt"
	"sort"
)

const (
	nReqs      = 20000
	intervalMs = 0.5
	serviceMs  = 5.0
	maxWaitMs  = 1000.0
)

// 原理版：排队模型的确定性仿真（不连任何数据库，纯算术）
// 每个连接有一个“下次可用时间” free[i]；请求按固定间隔到达，挑最早空闲的连接。
func simulate(poolSize int) (avgWait, p99, timeouts float64, ok int) {
	free := make([]float64, poolSize)
	lat := make([]float64, 0, nReqs)
	for i := 0; i < nReqs; i++ {
		t := float64(i) * intervalMs
		best := 0
		for j := 1; j < poolSize; j++ {
			if free[j] < free[best] {
				best = j
			}
		}
		start := t
		if free[best] > start {
			start = free[best]
		}
		wait := start - t
		if wait > maxWaitMs {
			timeouts++
			continue
		}
		ok++
		avgWait += wait
		free[best] = start + serviceMs
		lat = append(lat, wait+serviceMs)
	}
	if ok > 0 {
		avgWait /= float64(ok)
	}
	sort.Float64s(lat)
	if len(lat) > 0 {
		p99 = lat[len(lat)*99/100]
	}
	return
}

func main() {
	fmt.Printf("负载：%d 请求、%.0f QPS、每条 SQL 持有 %.0fms、等待上限 %.0fms\n\n",
		nReqs, 1/intervalMs*1000, serviceMs, maxWaitMs)
	fmt.Printf("%-10s %-12s %-12s %-12s %-12s\n", "池大小", "完成请求", "平均等待ms", "p99 延迟ms", "超时数")
	for _, size := range []int{5, 10, 20, 50, 100} {
		avg, p99, to, ok := simulate(size)
		fmt.Printf("%-10d %-12d %-12.1f %-12.1f %-12.0f\n", size, ok, avg, p99, to)
	}
	fmt.Println("\n理论容量 = 池大小 / 持有时间（5）；2000 QPS 需要 ≥ 10 个连接")
}
