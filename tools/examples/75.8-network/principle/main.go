// 75.8 仓网规划与分仓选址 —— 原理版：枚举候选仓组合，按“仓租 + 干线 + 末端 + 库存持有”算总成本与次日达覆盖率。
// 纯标准库，零外部依赖；数字为题目给定的示例模型（单位：万单/月、公里、万元/月）。
package main

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

type City struct {
	Name   string
	Orders float64 // 万单/月
}

type Warehouse struct {
	Name     string
	RentWan  float64 // 仓租，万元/月
	Capacity float64 // 仓容，万单/月
}

// 距离矩阵：行=仓，列=需求城市，单位公里（示例模型的近似公路里程）
var dist = map[string]map[string]float64{
	"上海仓": {"上海": 30, "杭州": 180, "南京": 300, "武汉": 700, "成都": 1900, "西安": 1400},
	"杭州仓": {"上海": 180, "杭州": 30, "南京": 280, "武汉": 650, "成都": 1800, "西安": 1350},
	"武汉仓": {"上海": 700, "杭州": 650, "南京": 500, "武汉": 30, "成都": 950, "西安": 700},
	"成都仓": {"上海": 1900, "杭州": 1800, "南京": 1500, "武汉": 950, "成都": 30, "西安": 700},
}

const (
	linehaulPerWanKm = 0.03 // 干线：万元/万单·公里（≈0.03 元/单·公里）
	lastmileBase     = 5.0  // 末端起步价：万元/万单（=5 元/单）
	lastmilePerKm    = 0.01 // 末端每公里：万元/万单·公里
	holdPerWan       = 0.8  // 库存持有：万元/万单（备 15 天、客单 80 元、月持有 2%）
	nextDayKm        = 500.0
	stockDays        = 15.0
	orderPrice       = 80.0
	holdRate         = 0.02
	skuStockWan      = 488.0 // 全量铺货（全 SKU 备 15 天）：总单量 12.2 万单 × 0.5 月 × 80 元 = 488 万元
)

type PlanResult struct {
	Whs      []string
	Assign   map[string]string // 城市 → 仓（唯一归属）
	CoverPct float64
	Rent     float64
	Linehaul float64
	Lastmile float64
	Holding  float64
	Total    float64
	OverCap  []string // 超容的仓
	Feasible bool
}

func evaluate(cities []City, whs []Warehouse, chosen []string) PlanResult {
	r := PlanResult{Whs: append([]string{}, chosen...), Assign: map[string]string{}}
	load := map[string]float64{}
	var nextDayOrders float64
	for _, c := range cities {
		bestWh, bestKm := "", math.MaxFloat64
		for _, w := range chosen {
			km := dist[w][c.Name]
			if km < bestKm || (km == bestKm && w < bestWh) {
				bestWh, bestKm = w, km
			}
		}
		r.Assign[c.Name] = bestWh // 唯一归属：一个城市只分给距离最近的仓
		load[bestWh] += c.Orders
		if bestKm <= nextDayKm {
			nextDayOrders += c.Orders
		}
		r.Linehaul += c.Orders * bestKm * linehaulPerWanKm
		r.Lastmile += c.Orders * (lastmileBase + lastmilePerKm*bestKm)
	}
	var totalOrders float64
	for _, c := range cities {
		totalOrders += c.Orders
	}
	r.CoverPct = nextDayOrders / totalOrders * 100
	r.Holding = totalOrders * holdPerWan
	for _, name := range chosen {
		for _, w := range whs {
			if w.Name == name {
				r.Rent += w.RentWan
				if load[name] > w.Capacity+1e-9 {
					r.OverCap = append(r.OverCap, fmt.Sprintf("%s 需 %.1f 万 > 仓容 %.1f 万", name, load[name], w.Capacity))
				}
			}
		}
	}
	r.Total = r.Rent + r.Linehaul + r.Lastmile + r.Holding
	r.Feasible = len(r.OverCap) == 0
	return r
}

func combos(n, k int, start int, cur []string, out *[][]string, names []string) {
	if len(cur) == k {
		*out = append(*out, append([]string{}, cur...))
		return
	}
	for i := start; i < n; i++ {
		combos(n, k, i+1, append(cur, names[i]), out, names)
	}
}

func fmtNames(whs []string) string {
	return strings.Join(whs, "+")
}

func main() {
	cities := []City{{"上海", 4.0}, {"杭州", 2.5}, {"南京", 2.0}, {"武汉", 1.5}, {"成都", 1.2}, {"西安", 1.0}}
	whs := []Warehouse{{"上海仓", 25, 12}, {"杭州仓", 25, 6}, {"武汉仓", 25, 5}, {"成都仓", 25, 4}}
	names := []string{"上海仓", "杭州仓", "武汉仓", "成都仓"}

	fmt.Println("== 1. 需求与候选仓 ==")
	var totalOrders float64
	for _, c := range cities {
		totalOrders += c.Orders
		fmt.Printf("需求城市 %s：%.1f 万单/月\n", c.Name, c.Orders)
	}
	fmt.Printf("合计 %.1f 万单/月；候选仓：", totalOrders)
	for i, w := range whs {
		if i > 0 {
			fmt.Print("、")
		}
		fmt.Printf("%s（仓租 %.0f 万/月，仓容 %.0f 万单/月）", w.Name, w.RentWan, w.Capacity)
	}
	fmt.Println()
	fmt.Printf("模型参数：干线 %.2f 元/单·公里；末端 %.0f 元/单 + %.2f 元/单·公里；库存持有 %.1f 万元/万单；次日达线 %.0f 公里\n\n",
		linehaulPerWanKm, lastmileBase, lastmilePerKm, holdPerWan, nextDayKm)

	fmt.Println("== 2. 枚举方案：选 1~3 个仓，按距离最近分配，算总成本 ==")
	fmt.Printf("%-14s %6s %8s %8s %8s %8s %10s %s\n", "方案", "仓数", "次日达%", "仓租", "干线", "末端", "合计", "结果")
	best := map[int]PlanResult{}
	for k := 1; k <= 3; k++ {
		var cs [][]string
		combos(len(names), k, 0, nil, &cs, names)
		for _, combo := range cs {
			// 只把距离矩阵里存在的仓纳入
			valid := true
			for _, n := range combo {
				if _, ok := dist[n]; !ok {
					valid = false
				}
			}
			if !valid {
				continue
			}
			r := evaluate(cities, whs, combo)
			status := "可行"
			if !r.Feasible {
				status = "超容：" + strings.Join(r.OverCap, "; ")
			}
			fmt.Printf("%-14s %6d %7.1f%% %8.2f %8.2f %8.2f %10.2f %s\n",
				fmtNames(combo), len(combo), r.CoverPct, r.Rent, r.Linehaul, r.Lastmile, r.Total, status)
			if r.Feasible {
				if cur, ok := best[k]; !ok || r.Total < cur.Total {
					best[k] = r
				}
			}
		}
	}

	fmt.Println("\n== 3. 每个仓数下的最优可行方案 ==")
	ks := []int{1, 2, 3}
	sort.Ints(ks)
	for _, k := range ks {
		r, ok := best[k]
		if !ok {
			fmt.Printf("选 %d 仓：没有可行方案\n", k)
			continue
		}
		fmt.Printf("选 %d 仓：%s，次日达 %.1f%%，总成本 %.2f 万元/月（仓租 %.2f + 干线 %.2f + 末端 %.2f + 持有 %.2f）\n",
			k, fmtNames(r.Whs), r.CoverPct, r.Total, r.Rent, r.Linehaul, r.Lastmile, r.Holding)
		fmt.Printf("  分仓规则：")
		order := []string{"上海", "杭州", "南京", "武汉", "成都", "西安"}
		parts := []string{}
		for _, c := range order {
			parts = append(parts, fmt.Sprintf("%s→%s", c, r.Assign[c]))
		}
		fmt.Println(strings.Join(parts, "，"))
	}

	fmt.Println("\n== 4. 反例：一个城市被分到两个仓（规则表没有唯一归属） ==")
	dup := map[string]float64{}
	// 上海被同时分给上海仓和杭州仓
	for _, c := range cities {
		if c.Name == "上海" {
			dup["上海仓"] += c.Orders
			dup["杭州仓"] += c.Orders
			continue
		}
		dup["上海仓"] += c.Orders
	}
	var dupTotal float64
	for _, v := range dup {
		dupTotal += v
	}
	fmt.Printf("按仓汇总的需求单量：上海仓 %.1f 万、杭州仓 %.1f 万，合计 %.1f 万，而真实需求只有 %.1f 万（多算 %.1f 万）\n",
		dup["上海仓"], dup["杭州仓"], dupTotal, totalOrders, dupTotal-totalOrders)

	fmt.Println("\n== 5. 反例：按“覆盖省份”乐观估次日达 vs 按距离表实际算 ==")
	k3 := best[3]
	if k3.Whs != nil {
		var sameCity float64
		for _, c := range cities {
			for _, w := range k3.Whs {
				if w == c.Name+"仓" {
					sameCity += c.Orders
				}
			}
		}
		fmt.Printf("选 3 仓（%s）：只看“仓所在城市”的覆盖 = %.1f 万单 = %.1f%%；按 500 公里线实际算 = %.1f%%（西安到成都 %.0f 公里，超线不算次日达）\n",
			fmtNames(k3.Whs), sameCity, sameCity/totalOrders*100, k3.CoverPct, dist["成都仓"]["西安"])
	}

	fmt.Println("\n== 6. 反例：每个仓都铺全量 SKU，库存翻倍 ==")
	days := func(stockWan float64) float64 {
		dailySales := totalOrders / 30 * orderPrice // 万元/天
		return stockWan / dailySales
	}
	oneWh := skuStockWan
	twoWhFull := skuStockWan * 2
	fmt.Printf("备货 %.0f 天、客单 %.0f 元：日均销售额 %.2f 万元/天\n", stockDays, orderPrice, totalOrders/30*orderPrice)
	fmt.Printf("按覆盖单量铺货（2 仓合计备一份）：库存 %.0f 万元，周转 %.1f 天\n", oneWh, days(oneWh))
	fmt.Printf("每仓铺全量 SKU（2 仓各备一份）：库存 %.0f 万元，周转 %.1f 天，月持有成本 %.2f 万 → %.2f 万\n",
		twoWhFull, days(twoWhFull), oneWh*holdRate, twoWhFull*holdRate)

	fmt.Println("\n== 7. 结论 ==")
	fmt.Println("选址不是“仓越多越快”：要枚举候选组合，把仓租、干线、末端、库存持有四笔钱加在一起看，再用仓容与距离线校验可行性；")
	fmt.Println("分仓规则必须让一个城市只有唯一归属仓，铺货按覆盖单量而不是全量复制。")
}
