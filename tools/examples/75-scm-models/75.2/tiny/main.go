package main

import "fmt"

// 一个包裹的运费 = 首重 8 元 + 续重 2 元/kg（每件 0.5kg）+ 0.006 元/km·件 + 操作 3 元/件
func parcelCost(km, qty int) float64 {
	return 8 + 2*float64(qty)*0.5 + 0.006*float64(km)*float64(qty) + 3*float64(qty)
}

type line struct {
	sku string
	qty int
}

type order struct {
	id, city string
	lines    []line
}

func main() {
	// 两个仓到两个城市的距离（km）：下标 0 = 上海仓，1 = 广州仓
	dist := map[string][2]int{"上海": {20, 1450}, "杭州": {180, 1250}}
	stock := map[string]map[string]int{
		"上海仓": {"A": 2, "B": 0},
		"广州仓": {"A": 0, "B": 3},
	}
	orders := []order{
		{"O1", "杭州", []line{{"A", 1}}},
		{"O2", "上海", []line{{"A", 1}, {"B", 1}}},
		{"O3", "上海", []line{{"A", 2}}},
	}
	for _, o := range orders {
		used := map[string]bool{} // 本单用到的仓
		for _, l := range o.lines {
			best, bestKm := "", 1<<30
			for i, w := range []string{"上海仓", "广州仓"} {
				if stock[w][l.sku] >= l.qty && dist[o.city][i] < bestKm {
					best, bestKm = w, dist[o.city][i]
				}
			}
			if best == "" {
				fmt.Printf("%s：%s 要 %d 件，无仓可发 → 缺货挂起\n", o.id, l.sku, l.qty)
				continue
			}
			stock[best][l.sku] -= l.qty
			used[best] = true
			fmt.Printf("%s：%s×%d ← %s（%dkm，%.2f 元）\n", o.id, l.sku, l.qty, best, bestKm, parcelCost(bestKm, l.qty))
		}
		if len(used) > 1 {
			fmt.Printf("%s：拆 %d 个包裹，加拆单费 12×%d = %d 元\n", o.id, len(used), len(used)-1, 12*(len(used)-1))
		}
	}
	// 库存分配口径：ATP = 现存量 − 预占 − 安全库存
	onHand, reserved, safety, perOrder := 100, 30, 0, 3
	atp := onHand - reserved - safety
	fmt.Printf("ATP = 现存量 %d − 预占 %d − 安全库存 %d = %d → 可放行 %d 单，余 %d 件\n",
		onHand, reserved, safety, atp, atp/perOrder, atp%perOrder)
}