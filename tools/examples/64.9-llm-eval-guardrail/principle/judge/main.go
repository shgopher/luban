// 20 条样本上对比 LLM judge 与人工判定：agreement 会被「都偏通过」拉高，kappa 扣掉随机一致。
package main

import "fmt"

var passes = []int{5, 5, 4, 0, 3, 5, 2, 5, 1, 4, 5, 0, 3, 5, 2, 4, 5, 1, 5, 3}
var judgePass = []bool{true, true, true, false, true, true, true, true, false, true,
	true, false, true, true, true, true, true, false, true, true}

func main() {
	n := len(passes)
	truth := make([]bool, n)
	for i, c := range passes {
		truth[i] = c > 0 // 人工判定：这个任务只要通过过就算达标
	}
	agree, jp, tp := 0, 0, 0
	var gaps []int
	for i := range judgePass {
		if judgePass[i] == truth[i] {
			agree++
		} else {
			gaps = append(gaps, i+1)
		}
		if judgePass[i] {
			jp++
		}
		if truth[i] {
			tp++
		}
	}
	nn := float64(n)
	po := float64(agree) / nn
	pe := (float64(jp)/nn)*(float64(tp)/nn) + (1-float64(jp)/nn)*(1-float64(tp)/nn)
	kappa := (po - pe) / (1 - pe)
	fmt.Printf("=== LLM-as-judge：%d 条样本 ===\n", n)
	fmt.Printf("judge 通过 %d/%d，人工通过 %d/%d\n", jp, n, tp, n)
	fmt.Printf("agreement = %.2f（%d/%d）\n", po, agree, n)
	fmt.Printf("随机一致率 pe = %.2f\n", pe)
	fmt.Printf("Cohen's kappa = %.2f\n", kappa)
	fmt.Printf("分歧样本：第 %v 条\n", gaps)
}
