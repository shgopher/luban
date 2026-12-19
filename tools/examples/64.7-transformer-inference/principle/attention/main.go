// 原理版一：4 个 token、4 维向量，手算因果自注意力（固定 Q/K 便于纸上核对）。
package main

import (
	"fmt"
	"math"
)

func softmax(x []float64) []float64 {
	m, sum := x[0], 0.0
	for _, v := range x {
		if v > m {
			m = v
		}
	}
	out := make([]float64, len(x))
	for i, v := range x {
		out[i] = math.Exp(v - m) // 减最大值，防 exp 溢出
		sum += out[i]
	}
	for i := range out {
		out[i] /= sum
	}
	return out
}

func main() {
	Q := [][]float64{{1, 0, 1, 0}, {0, 1, 0, 1}, {1, 1, 0, 0}, {0, 0, 1, 1}}
	K := [][]float64{{1, 0, 0, 1}, {0, 1, 1, 0}, {1, 0, 1, 0}, {0, 1, 0, 1}}
	fmt.Println("seq=4, d=4, 因果自注意力权重（每行和为 1）：")
	for i := range Q {
		scores := make([]float64, len(K))
		for j := range K {
			if j > i { // 因果掩码：不能看右边的 token
				scores[j] = math.Inf(-1)
				continue
			}
			dot := 0.0
			for d := range Q[i] {
				dot += Q[i][d] * K[j][d]
			}
			scores[j] = dot / math.Sqrt(float64(len(Q[i]))) // 除以 √d
		}
		fmt.Printf("token%d:", i)
		for _, x := range softmax(scores) {
			fmt.Printf(" %.3f", x)
		}
		fmt.Println()
	}
}
