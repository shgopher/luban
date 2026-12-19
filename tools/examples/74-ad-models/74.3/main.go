package main

import (
	"fmt"
	"sort"
)

type ad struct {
	name, mode       string
	bid, pctr, pcvr float64
}

// eCPM 把四种计费方式的出价折算成同一个千次曝光价，才能放在一起比。
func (a ad) eCPM() float64 {
	switch a.mode {
	case "CPM":
		return a.bid
	case "CPC":
		return a.bid * a.pctr * 1000
	default: // CPA / oCPX
		return a.bid * a.pctr * a.pcvr * 1000
	}
}

func main() {
	ads := []ad{
		{"A 品牌 CPM", "CPM", 18, 0.018, 0},
		{"B 效果 CPC", "CPC", 1.20, 0.025, 0},
		{"C 转化 CPA", "CPA", 28, 0.030, 0.035},
		{"D oCPX", "oCPX", 45, 0.028, 0.040},
	}
	sort.Slice(ads, func(i, j int) bool { return ads[i].eCPM() > ads[j].eCPM() })
	for i, a := range ads {
		fmt.Printf("第 %d 名 %-10s eCPM %6.2f 元\n", i+1, a.name, a.eCPM())
	}
	win, second := ads[0], ads[1]
	fmt.Printf("一价：%.2f 元/次转化\n", win.eCPM()/1000/win.pctr/win.pcvr)
	price := second.eCPM() + 0.01 // 二价：第二名的 eCPM 加最小加价 0.01 元
	fmt.Printf("二价：%.2f + 0.01 = %.2f，折回 %.2f 元/次转化\n",
		second.eCPM(), price, price/1000/win.pctr/win.pcvr)
}