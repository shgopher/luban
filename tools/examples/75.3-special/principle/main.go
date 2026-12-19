// 75.3 特殊品类仓储：混放矩阵、冷链温控暴露、大件计费重
package main

import "fmt"

// Category 是仓储品类；MixWith 列出允许放同一库区的其他品类。
type Category struct {
	Name    string
	Temp    string
	MixWith []string
}

func canMix(cats map[string]Category, a, b string) bool {
	for _, x := range cats[a].MixWith {
		if x == b {
			return true
		}
	}
	return false
}

// TempLog 是一段温度记录：温度与持续分钟数。
type TempLog struct {
	TempC   float64
	Minutes int
}

// coldExposure 累计偏离温区的分钟数：高于 hi 或低于 lo 都算偏离。
func coldExposure(logs []TempLog, lo, hi float64) int {
	total := 0
	for _, l := range logs {
		if l.TempC > hi || l.TempC < lo {
			total += l.Minutes
		}
	}
	return total
}

// 大件计费重：体积重 = 长*宽*高/6000；计费重取实重与体积重的较大者。
func chargeWeight(l, w, h int, actual float64) (vol, charge float64) {
	vol = float64(l*w*h) / 6000.0
	charge = actual
	if vol > charge {
		charge = vol
	}
	return
}

func main() {
	cats := map[string]Category{
		"常温百货": {Name: "常温百货", Temp: "常温", MixWith: []string{"常温百货", "大件"}},
		"冷藏药品": {Name: "冷藏药品", Temp: "2-8℃", MixWith: []string{"冷藏药品"}},
		"冷冻食品": {Name: "冷冻食品", Temp: "≤-18℃", MixWith: []string{"冷冻食品"}},
		"危化品":  {Name: "危化品", Temp: "常温", MixWith: []string{"危化品"}},
		"大件":   {Name: "大件", Temp: "常温", MixWith: []string{"大件", "常温百货"}},
	}
	pairs := [][2]string{
		{"常温百货", "常温百货"}, {"常温百货", "冷藏药品"}, {"冷藏药品", "冷冻食品"},
		{"冷藏药品", "冷藏药品"}, {"危化品", "常温百货"}, {"危化品", "危化品"},
		{"大件", "常温百货"}, {"大件", "冷藏药品"}, {"大件", "大件"}, {"大件", "危化品"},
	}
	fmt.Println("=== 1. 混放矩阵（同库区能否混放）===")
	for _, p := range pairs {
		verdict := "拒绝"
		if canMix(cats, p[0], p[1]) {
			verdict = "允许"
		}
		fmt.Printf("%s(%s) + %s(%s) → %s\n", p[0], cats[p[0]].Temp, p[1], cats[p[1]].Temp, verdict)
	}

	fmt.Println("=== 2. 冷链温控暴露（2-8℃ 药品，超温累计上限 30 分钟）===")
	batches := []struct {
		ID   string
		Logs []TempLog
	}{
		{"B1", []TempLog{{9.2, 12}, {7.5, 10}, {10.1, 8}}},
		{"B2", []TempLog{{8.5, 15}, {11.0, 20}}},
		{"B3", []TempLog{{7.9, 60}, {-0.5, 5}}},
	}
	for _, b := range batches {
		m := coldExposure(b.Logs, 2, 8)
		verdict := "放行"
		if m > 30 {
			verdict = "隔离待质量判定"
		}
		fmt.Printf("%s 偏离累计 %d 分钟 → %s\n", b.ID, m, verdict)
	}

	fmt.Println("=== 3. 大件计费重（体积重 = 长×宽×高 / 6000，取大者）===")
	items := []struct {
		Name    string
		L, W, H int
		Actual  float64
	}{
		{"三人沙发", 180, 90, 85, 85},
		{"餐桌", 160, 90, 75, 60},
		{"铁艺书架", 100, 40, 200, 140},
		{"边几", 60, 60, 55, 12},
	}
	for _, it := range items {
		vol, ch := chargeWeight(it.L, it.W, it.H, it.Actual)
		by := "实重"
		if vol > it.Actual {
			by = "体积重"
		}
		longest := it.L
		if it.W > longest {
			longest = it.W
		}
		if it.H > longest {
			longest = it.H
		}
		extra := "普通快递"
		if longest > 150 || ch > 100 {
			extra = "需尾板车+两人搬运"
		}
		fmt.Printf("%s %d×%d×%dcm 实重 %.1f kg 体积重 %.1f kg 计费重 %.1f kg（按%s）→ %s\n",
			it.Name, it.L, it.W, it.H, it.Actual, vol, ch, by, extra)
	}
}
