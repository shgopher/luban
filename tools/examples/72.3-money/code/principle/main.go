// 命令 principle：不装数据库、不联网，只用标准库把四个坑各跑一遍。
package main

import (
	"encoding/json"
	"fmt"
	"math"
)

// roundHalfUp：num/den 精确四舍五入到整数（远离零），全程整数分。
func roundHalfUp(num, den int64) int64 {
	if num >= 0 {
		return (num + den/2) / den
	}
	return -((-num + den/2) / den)
}

// split：最大余数法。先整除得基础份额、记余数，再把剩下的单位按余数从大到小逐份 +1。
func split(total int64, w []int64) []int64 {
	var sum, used int64
	for _, x := range w {
		sum += x
	}
	out, rem := make([]int64, len(w)), make([]int64, len(w))
	for i, x := range w {
		out[i], rem[i] = total*x/sum, total*x%sum
		used += out[i]
	}
	for left := total - used; left > 0; left-- {
		best := 0
		for i := range out {
			if rem[i] > rem[best] {
				best = i
			}
		}
		out[best]++
		rem[best] = -1 // 补过的不再参与
	}
	return out
}

func main() {
	x := 1.005
	fmt.Printf("1.005 的真实值 %.17f；×100 = %.17f；按 float64 舍 = %.2f\n",
		x, x*100, math.Floor(x*100+0.5)/100)
	per, whole := roundHalfUp(3333*950, 10000), roundHalfUp(3333*2*950, 10000)
	fmt.Printf("逐行税 %d 分 ×2 = %d 分；合计税 %d 分；差 %d 分/单\n", per, per*2, whole, per*2-whole)
	fmt.Printf("独立舍入 [3333 3333 3333] 合计 %d 分；最大余数法 %v 合计 %d 分\n",
		3333*3, split(10000, []int64{1, 1, 1}), 10000)
	big := int64(9007199254740993)
	js, _ := json.Marshal(map[string]int64{"amount_minor": big})
	var back map[string]float64
	_ = json.Unmarshal(js, &back)
	fmt.Printf("%s → float64 解析 %.0f（等于原值: %v）\n", js, back["amount_minor"], int64(back["amount_minor"]) == big)
}
