// 每个任务采样 n=5 次，记录其中通过次数 c；算出 pass@1、pass@5 和 bootstrap 置信区间。
package main

import (
	"fmt"
	"math/rand"
	"sort"
)

var passes = []int{5, 5, 4, 0, 3, 5, 2, 5, 1, 4, 5, 0, 3, 5, 2, 4, 5, 1, 5, 3}

func comb(n, k int) int {
	if k < 0 || k > n {
		return 0
	}
	r := 1
	for i := 1; i <= k; i++ {
		r = r * (n - i + 1) / i
	}
	return r
}

// pass@k = 1 - C(n-c,k)/C(n,k)：n 次采样里至少 1 次通过的概率。
func passAtK(n, c, k int) float64 {
	return 1 - float64(comb(n-c, k))/float64(comb(n, k))
}

func mean(xs []float64) float64 {
	s := 0.0
	for _, x := range xs {
		s += x
	}
	return s / float64(len(xs))
}

func main() {
	n, k := 5, 5
	p1 := make([]float64, len(passes))
	p5 := make([]float64, len(passes))
	for i, c := range passes {
		p1[i] = passAtK(n, c, 1)
		p5[i] = passAtK(n, c, k)
	}
	fmt.Printf("=== %d 个任务 × %d 次采样 ===\n", len(passes), n)
	fmt.Printf("pass@1 = %.3f\npass@5 = %.3f\n", mean(p1), mean(p5))

	// 有放回重采样 2000 次，用 2.5% / 97.5% 分位当 95% 置信区间。
	r := rand.New(rand.NewSource(42))
	boots := make([]float64, 2000)
	for b := range boots {
		s := 0.0
		for i := 0; i < len(p1); i++ {
			s += p1[r.Intn(len(p1))]
		}
		boots[b] = s / float64(len(p1))
	}
	sort.Float64s(boots)
	fmt.Printf("pass@1 95%% CI = [%.3f, %.3f]（bootstrap 2000 次，seed=42）\n", boots[50], boots[1949])
}
