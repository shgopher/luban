// 4.8 供应商评估原理版：硬门槛淘汰 + 加权打分 + 敏感性检验。
// 纯标准库，go run . 即可跑；数据写死在 main 里，便于手算对拍。
package main

import (
	"fmt"
	"sort"
)

// Vendor 是一家供应商的原始评分（各维度 10 分制）与四项门槛证据。
type Vendor struct {
	name                       string
	fn, st, comp, cost, service float64 // 功能 / 稳定 / 安全合规 / 成本 / 服务
	cert, slaOK, export, finance bool   // 资质 / SLA≥99.9% / 数据可导出 / 财务正常
}

// gate 返回未通过的门槛名；空切片表示全部通过。
// 门槛是布尔证据，不参与加权分数——一票否决。
func gate(v Vendor) []string {
	var bad []string
	if !v.cert {
		bad = append(bad, "资质")
	}
	if !v.slaOK {
		bad = append(bad, "SLA")
	}
	if !v.export {
		bad = append(bad, "数据可导出")
	}
	if !v.finance {
		bad = append(bad, "财务")
	}
	return bad
}

// score 是加权打分：Σ(维度分 × 权重)。权重顺序必须与 dims 一致。
func score(v Vendor, w [5]float64) float64 {
	return v.fn*w[0] + v.st*w[1] + v.comp*w[2] + v.cost*w[3] + v.service*w[4]
}

var dims = [5]string{"功能", "稳定", "安全合规", "成本", "服务"}

type result struct {
	name  string
	score float64
}

func main() {
	vendors := []Vendor{
		{"A", 9, 7, 6, 8, 7, true, true, true, true},
		{"B", 7, 9, 9, 5, 8, true, true, true, true},
		{"C", 6, 6, 8, 9, 6, true, true, true, true},
		{"D", 10, 9, 7, 9, 8, false, true, true, true}, // 功能/成本最高，但无资质
	}

	fmt.Println("== 第一步：硬门槛淘汰（不参与打分） ==")
	var alive []Vendor
	for _, v := range vendors {
		if bad := gate(v); len(bad) > 0 {
			fmt.Printf("%s  淘汰：缺%s\n", v.name, join(bad))
			continue
		}
		fmt.Printf("%s  通过\n", v.name)
		alive = append(alive, v)
	}

	sets := []struct {
		name string
		w    [5]float64
	}{
		{"默认 .30/.25/.20/.15/.10", [5]float64{.30, .25, .20, .15, .10}},
		{"合规成本加重 .15/.25/.25/.25/.10", [5]float64{.15, .25, .25, .25, .10}},
		{"功能主导 .50/.15/.10/.15/.10", [5]float64{.50, .15, .10, .15, .10}},
	}

	for _, s := range sets {
		fmt.Printf("\n== 第二步：加权打分 [%s] ==\n", s.name)
		fmt.Printf("权重：%s=%.2f %s=%.2f %s=%.2f %s=%.2f %s=%.2f\n",
			dims[0], s.w[0], dims[1], s.w[1], dims[2], s.w[2], dims[3], s.w[3], dims[4], s.w[4])
		var rs []result
		for _, v := range alive {
			rs = append(rs, result{v.name, score(v, s.w)})
		}
		sort.Slice(rs, func(i, j int) bool { return rs[i].score > rs[j].score })
		for _, r := range rs {
			fmt.Printf("  %s %.2f\n", r.name, r.score)
		}
		gap := rs[0].score - rs[1].score
		fmt.Printf("  冠军=%s 领先=%.2f\n", rs[0].name, gap)
	}

	// D 若不被门槛淘汰，默认权重下分数最高——用数字说明「为什么门槛不能折算成分数」。
	fmt.Println("\n== 对照：若把 D 也计分（默认权重） ==")
	fmt.Printf("  D %.2f（无资质，已被淘汰，不计入排名）\n", score(vendors[3], sets[0].w))
}

func join(xs []string) string {
	s := ""
	for i, x := range xs {
		if i > 0 {
			s += "/"
		}
		s += x
	}
	return s
}
