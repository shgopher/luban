// 原理版二：同样一份代码、同样三条样本，为什么重训两次会得到不同结果。
// 迷你线性模型 y = w*x：1 个参数 w，MSE 损失，随机梯度下降（SGD）更新 1 轮。
package main

import (
	"fmt"
	"math/rand"
)

var (
	xs = []float64{1, 2, 3}
	ys = []float64{2.5, 3.9, 6.2} // 观测值带噪声，不正好落在 y=2x 上
)

// train 按 order 指定的顺序逐条更新 w：grad = 2*(w*x - y)*x，w -= lr*grad。
func train(order []int, lr float64) (float64, float64) {
	w := 0.0 // 初值固定为 0；真实训练里初值常由随机种子决定
	for _, i := range order {
		grad := 2 * (w*xs[i] - ys[i]) * xs[i]
		w -= lr * grad
	}
	var mse float64
	for i := range xs {
		d := w*xs[i] - ys[i]
		mse += d * d
	}
	return w, mse / float64(len(xs))
}

func main() {
	lr := 0.1
	fixed := []int{0, 1, 2}

	w1, m1 := train(fixed, lr)
	w2, m2 := train(fixed, lr)
	fmt.Printf("固定顺序 %v：run1 w=%.4f mse=%.4f  run2 w=%.4f mse=%.4f  identical=%v\n",
		fixed, w1, m1, w2, m2, w1 == w2)

	for _, seed := range []int64{8, 2} {
		r := rand.New(rand.NewSource(seed))
		order := r.Perm(3) // 不固定数据顺序：每次打乱的结果不同
		w, mse := train(order, lr)
		fmt.Printf("种子 %-4d 打乱顺序 %v：w=%.4f mse=%.4f\n", seed, order, w, mse)
	}
	fmt.Println("\n结论：同序同配置两次结果逐位相同；顺序或种子一变，w 与 MSE 都变——所以要记录种子与数据顺序。")
}