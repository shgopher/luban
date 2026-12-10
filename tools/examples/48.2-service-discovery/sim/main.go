package main

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
)

// 实例在心跳周期内随机时刻死亡；注册中心在 lastHB+TTL 摘除。
// 死亡时刻距上一次心跳的间隔均匀分布在 [0, 心跳间隔]，所以延迟落在 (TTL-心跳, TTL]。
func detectDelays(hb, ttl float64, n int) (p50, p99 float64) {
	r := rand.New(rand.NewSource(42))
	ds := make([]float64, n)
	for i := range ds {
		ds[i] = ttl - r.Float64()*hb
	}
	sort.Float64s(ds)
	return ds[n/2], ds[int(float64(n)*0.99)]
}

// 误摘：存活实例因 GC/STW 暂停超过 TTL 没发心跳。
// 暂停时长服从对数正态（中位数 0.5s），返回每天误摘次数。
func falseRemovalsPerDay(ttl, instances, pausesPerDay, sigma float64) float64 {
	r := rand.New(rand.NewSource(7))
	const samples = 2000000
	over := 0
	for i := 0; i < samples; i++ {
		if 0.5*math.Exp(sigma*r.NormFloat64()) > ttl {
			over++
		}
	}
	return instances * pausesPerDay * float64(over) / samples
}

func main() {
	fmt.Println("心跳 5s，检测延迟（实例死亡到被摘除）")
	for _, ttl := range []float64{15, 30, 60} {
		p50, p99 := detectDelays(5, ttl, 100000)
		fmt.Printf("TTL=%2.0fs  P50=%.1fs  P99=%.1fs\n", ttl, p50, p99)
	}

	fmt.Println("\n1000 实例、每实例每天 2 次 GC 暂停（对数正态，中位数 0.5s）")
	fmt.Printf("%-6s %-10s %-14s %-14s\n", "sigma", "TTL", "误摘/天", "误摘/年")
	for _, sigma := range []float64{1.0, 1.5} {
		for _, ttl := range []float64{15, 30, 60} {
			perDay := falseRemovalsPerDay(ttl, 1000, 2, sigma)
			fmt.Printf("%-6.1f %-10.0f %-14.2f %-14.0f\n", sigma, ttl, perDay, perDay*365)
		}
	}
	fmt.Printf("\n心跳写入 QPS（1000 实例 / 5s）：%.0f\n", 1000/5.0)
}
