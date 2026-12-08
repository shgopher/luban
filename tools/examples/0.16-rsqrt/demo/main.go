package main

import (
	"fmt"
	"math"
)

// invSqrt 返回 1/√x 的近似值：magic 决定初值，iters 决定迭代几次。
func invSqrt(x float32, magic uint32, iters int) float32 {
	i := math.Float32bits(x)   // 把 32 位当整数读，而不是当浮点读
	i = magic - (i >> 1)       // I_y ≈ R − ½·I_x：一次减法 + 一次右移
	y := math.Float32frombits(i)
	for k := 0; k < iters; k++ {
		y = y * (1.5 - 0.5*x*y*y) // 牛顿迭代：y ← y(1.5 − 0.5xy²)
	}
	return y
}

func main() {
	const magic = 0x5f3759df // Quake III 原值
	for _, x := range []float32{4, 3.14, 0.25, 100} {
		y := invSqrt(x, magic, 1)
		exact := 1 / math.Sqrt(float64(x))
		fmt.Printf("x=%-6v y=%.9f  exact=%.9f  相对误差=%+.3e\n",
			x, y, exact, (float64(y)-exact)/exact)
	}
}
