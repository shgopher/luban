// 原理版：只保留「累计成本 + 回本点」两个动作，说明三年账是怎么算出来的。
// 与生产版 main.go 用同一组参数；精确明细与敏感性网格见生产版。
package main

import (
	"fmt"
	"math"
)

type item struct {
	monthly float64 // 首年每月成本（万元）
	grow    float64 // 每个合同年的涨幅
}

// cum 返回第 m 个月末的累计成本（万元）；m 从 0 起，含一次性投入 init。
// 每个合同年价格跳一次档：第 i 月的成本乘以 (1+grow)^(i/12)。
func cum(init float64, xs []item, m int) float64 {
	s := init
	for i := 0; i < m; i++ {
		for _, x := range xs {
			s += x.monthly * math.Pow(1+x.grow, float64(i/12))
		}
	}
	return s
}

// payback 返回自建累计首次低于买的月份（1..36）；36 个月都没追上返回 0。
func payback(selfInit float64, self []item, buyInit float64, buy []item) int {
	for m := 1; m <= 36; m++ {
		if cum(selfInit, self, m) < cum(buyInit, buy, m) {
			return m
		}
	}
	return 0
}

func main() {
	self := []item{{28.8, 0.08}, {80.0 / 12, 0.35}, {15.0 / 12, 0}, {15.0 / 12, 0.10}}
	buy := []item{{5.4, 0.08}, {32, 0.38}, {20.0 / 12, 0.15}}
	fmt.Printf("自建三年累计 %.1f 万\n", cum(200, self, 36))
	fmt.Printf("买三年累计   %.1f 万\n", cum(40, buy, 36))
	fmt.Printf("回本点       第 %d 月\n", payback(200, self, 40, buy))
}
