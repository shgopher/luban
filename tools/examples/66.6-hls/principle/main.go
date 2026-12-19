package main

import (
	"fmt"
	"math"
)

// cut:「第 i 片终点 = 第一个 >= i*target 的关键帧」，尾巴按 total 截断。
func cut(keys []float64, target, total float64) []float64 {
	var out []float64
	prev, i := 0.0, 1
	for seg := 1; i < len(keys); seg++ {
		for i < len(keys) && keys[i] < float64(seg)*target-1e-9 { i++ }
		if i >= len(keys) { break }
		out = append(out, keys[i]-prev)
		prev, i = keys[i], i+1
	}
	if total-prev > 1e-9 { out = append(out, total-prev) }
	return out
}

func main() {
	names := []string{"g1 2s GOP", "g2 1s GOP", "g3 1.5s GOP", "g4 抖动源"}
	keys := [][]float64{{0, 2, 4, 6, 8, 10}, {0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11}, {0, 1.5, 3, 4.5, 6, 7.5, 9, 10.5}, {0, 2, 2.7, 4.2, 5.96667, 7.96667, 8.13333, 9.86667, 11.0667}}
	for n, ks := range keys {
		d := cut(ks, 2, 12)
		mn, mx, mean, sd := d[0], d[0], 0.0, 0.0
		for _, v := range d { mean += v; mn, mx = math.Min(mn, v), math.Max(mx, v) }
		mean /= float64(len(d))
		for _, v := range d { sd += (v - mean) * (v - mean) }
		fmt.Printf("%-12s 切片数=%d min=%.3f max=%.3f 均值=%.3f 标准差=%.3f TARGET=%.0f 序列=%v\n", names[n], len(d), mn, mx, mean, math.Sqrt(sd/float64(len(d))), math.Ceil(mx), d)
	}
}