// 模拟共享测试环境队列 vs 按 PR 起预览环境，对比等待时间与环境占用。
package main

import (
	"fmt"
	"sort"
)

type job struct {
	arrival, start, end int // 单位：分钟
}

func simulate(nEnv, nJob, arrivalEvery, duration int) []job {
	free := make([]int, nEnv) // 每套环境下一次空闲的时刻
	jobs := make([]job, 0, nJob)
	for i := 0; i < nJob; i++ {
		arrival := i * arrivalEvery
		best := 0
		for e := 1; e < nEnv; e++ {
			if free[e] < free[best] {
				best = e
			}
		}
		start := arrival
		if free[best] > start {
			start = free[best]
		}
		end := start + duration
		free[best] = end
		jobs = append(jobs, job{arrival, start, end})
	}
	sort.Slice(free, func(i, j int) bool { return free[i] < free[j] })
	return jobs
}

func stats(jobs []job) (sumWait, maxWait, lastEnd int) {
	for _, j := range jobs {
		w := j.start - j.arrival
		sumWait += w
		if w > maxWait {
			maxWait = w
		}
		if j.end > lastEnd {
			lastEnd = j.end
		}
	}
	return
}

func peak(jobs []job) int {
	m := 0
	for _, a := range jobs {
		c := 0
		for _, b := range jobs {
			if b.start <= a.start && a.start < b.end {
				c++
			}
		}
		if c > m {
			m = c
		}
	}
	return m
}

func main() {
	// 输入：10 个变更，每 30 分钟来一个，每次占环境 120 分钟。
	// 方案 A：共享池只有 4 套环境，排队复用；方案 B：每个 PR 起一套预览环境，TTL 到期回收。
	const nJob, arrivalEvery, duration = 10, 20, 90
	shared := simulate(3, nJob, arrivalEvery, duration)
	sumWait, maxWait, lastEnd := stats(shared)
	fmt.Printf("共享池 3 套：%d 个变更，平均等待 %.0f 分钟，最久 %.0f 分钟，最后完成于 %d 分钟\n",
		nJob, float64(sumWait)/float64(nJob), float64(maxWait), lastEnd)

	preview := simulate(nJob, nJob, arrivalEvery, duration) // 每个 PR 一套
	sumWait2, maxWait2, lastEnd2 := stats(preview)
	busy := nJob * duration / 60
	fmt.Printf("预览环境每 PR 一套：平均等待 %.0f 分钟，最久 %.0f 分钟，最后完成于 %d 分钟\n",
		float64(sumWait2)/float64(nJob), float64(maxWait2), lastEnd2)
	fmt.Printf("环境消耗（忙时）：%d 环境·小时；并发峰值：共享池 %d 套，预览方案 %d 套\n",
		busy, peak(shared), peak(preview))
	fmt.Printf("判定：共享池总等待 %d 分钟，预览方案等待 0；代价是并发环境峰值从 %d 套升到 %d 套，靠 TTL 回收与配额封顶\n",
		sumWait, peak(shared), peak(preview))
}
