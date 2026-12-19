package main

import (
	"fmt"
	"math/rand"
)

func main() {
	const orders, rate, val = 10000, 0.08, 100.0
	n := int(orders * rate)
	// 策略 A：全回中心仓，单件成本 17 元；55% 按 60 元再售、25% 按 30 元降级
	costA, recovA := 17.0*float64(n), (0.55*60+0.25*30)*float64(n)
	lossA := val*float64(n) - recovA + costA
	// 策略 B：按原因分布抽 800 单，逐单累加成本、回收、天数
	names := []string{"无理由", "尺码不符", "质量问题", "运输破损", "其他"}
	shares := []float64{0.45, 0.20, 0.20, 0.10, 0.05}
	costs := []float64{8, 8, 4, 2, 17}
	recovs := []float64{57, 57, 50, 30, 40}
	days := []float64{2, 2, 7, 1, 5}
	r, counts := rand.New(rand.NewSource(2026)), make([]int, len(names))
	costB, recovB, daysB := 0.0, 0.0, 0.0
	for i := 0; i < n; i++ {
		x, sum := r.Float64(), 0.0
		for k := range names {
			sum += shares[k]
			if x <= sum {
				counts[k]++
				costB, recovB, daysB = costB+costs[k], recovB+recovs[k], daysB+days[k]
				break
			}
		}
	}
	lossB := val*float64(n) - recovB + costB
	for k, name := range names {
		fmt.Printf("%s %d 件  ", name, counts[k])
	}
	fmt.Printf("\nA：成本 %.0f 回收 %.0f（%.1f%%）净损失 %.0f 5.0 天\n", costA, recovA, 100*recovA/(val*float64(n)), lossA)
	fmt.Printf("B：成本 %.0f 回收 %.0f（%.1f%%）净损失 %.0f %.1f 天\n", costB, recovB, 100*recovB/(val*float64(n)), lossB, daysB/float64(n))
	fmt.Printf("B 比 A 少损失 %.0f 元（%.0f%%），缩短 %.1f 天\n", lossA-lossB, 100*(lossA-lossB)/lossA, 5.0-daysB/float64(n))
}
