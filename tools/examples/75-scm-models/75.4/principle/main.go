package main

import (
	"fmt"
	"math"
	"sort"
)

// p50 取历史耗时排序后的中位数：样本为偶数时取中间两个数的平均
func p50(a []float64) float64 {
	b := append([]float64(nil), a...)
	sort.Float64s(b)
	n := len(b)
	if n%2 == 1 {
		return b[n/2]
	}
	return (b[n/2-1] + b[n/2]) / 2
}

func main() {
	// 历史 10 单的四段耗时（小时）：揽收 / 干线 / 分拨 / 末端
	pick := []float64{4, 5, 5, 6, 6, 7, 7, 8, 9, 10}
	line := []float64{20, 22, 24, 26, 28, 30, 32, 34, 36, 40}
	hub := []float64{8, 9, 10, 11, 12, 13, 14, 15, 16, 18}
	last := []float64{12, 14, 16, 18, 20, 22, 24, 26, 28, 30}
	sp, sl, sh, sx := p50(pick), p50(line), p50(hub), p50(last)
	fmt.Printf("历史中位数：揽收 %.1fh / 干线 %.0fh / 分拨 %.1fh / 末端 %.0fh\n", sp, sl, sh, sx)

	// 运单 w1：揽收实际 6h，干线实际 30h，分拨实际 14h，末端实际 20h
	actualPick, actualLine, actualHub, actualLast := 6.0, 30.0, 14.0, 20.0
	actual := actualPick + actualLine + actualHub + actualLast
	atOrder := sp + sl + sh + sx               // 下单时：四段都还没有实际值，全用中位数
	atHub := actualPick + actualLine + sh + sx // 到分拨后：已发生两段换成实际值
	fmt.Printf("w1 实际总耗时：%.0fh\n", actual)
	fmt.Printf("下单时 ETA：%.1fh，误差 %.1fh\n", atOrder, math.Abs(atOrder-actual))
	fmt.Printf("到分拨后 ETA：%.1fh，误差 %.1fh\n", atHub, math.Abs(atHub-actual))
}