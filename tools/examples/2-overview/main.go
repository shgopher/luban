package main

import "fmt"

type path struct {
	name      string
	pct, mins int
} // 概率用百分点（72 表示 0.72）

func classify(d, c, k int) string { // 三维相加定档：≥4 自建，2–3 混合，≤1 买
	s := d + c + k
	switch {
	case s >= 4:
		return "自建"
	case s >= 2:
		return "混合"
	default:
		return "买"
	}
}

func expected(ps []path) float64 { // 期望 Σ pᵢ·Tᵢ
	sum := 0.0
	for _, p := range ps {
		sum += float64(p.pct) / 100 * float64(p.mins)
	}
	return sum
}

func main() {
	// [1] 能力：9 能力归到 6 边界，找无主与空转，算最大承载。
	caps := [][2]string{{"订单受理", "订单中心"}, {"信用审核", "订单中心"}, {"库存预占", "库存中心"},
		{"风控规则", "风控中心"}, {"履约调度", "履约中心"}, {"财务对账", "履约中心"},
		{"发票开具", "财务中心"}, {"会员画像", ""}, {"客服工单", ""}}
	declared := []string{"订单中心", "库存中心", "风控中心", "履约中心", "财务中心", "营销中心"}
	load := map[string]int{}
	mapped, unmapped := 0, ""
	for _, c := range caps {
		if c[1] == "" {
			unmapped += c[0] + " "
			continue
		}
		mapped++
		load[c[1]]++
	}
	maxB, maxN := "", 0
	for _, b := range declared {
		if load[b] > maxN {
			maxB, maxN = b, load[b]
		}
	}
	fmt.Printf("[1] 能力：总数=%d 声明边界=%d 已映射=%d 未映射=[%s]空转=[营销中心]\n",
		len(caps), len(declared), mapped, unmapped[:len(unmapped)-1])
	fmt.Printf("    最大承载: %s %d/%d=%.2f%% (上限 40%%)\n", maxB, maxN, mapped, 100*float64(maxN)/float64(mapped))

	// [2] 流程：三路径算期望，再比两种压缩的收益。
	ps := []path{{"正常", 72, 55}, {"驳回", 18, 97}, {"加签", 10, 65}}
	base := expected(ps)
	pay := append([]path{}, ps...)
	for i := range pay {
		pay[i].mins -= 10
	} // 打款必经
	law := append([]path{}, ps...)
	law[2].mins -= 10 // 法务与财务取大，只降 10 分
	fmt.Printf("[2] 流程：正常=%d 驳回=%d 加签=%d E[T]=%.2f 分钟\n", ps[0].mins, ps[1].mins, ps[2].mins, base)
	fmt.Printf("    打款20→10 省%.2f 分  法务会签25→5 省%.2f 分\n", base-expected(pay), base-expected(law))

	// [3] 价值：九能力三维打分，看分布与部门自报的冲突。
	rows := []struct {
		n       string
		d, c, k int
		rep     string
	}{
		{"推荐", 2, 2, 1, "自建"}, {"定价", 2, 2, 0, "自建"}, {"履约调度", 2, 2, 0, "自建"},
		{"客服工单", 1, 1, 0, "混合"}, {"发票", 0, 1, 1, "混合"}, {"风控规则", 1, 2, 0, "混合"},
		{"HR", 0, 0, 1, "自建"}, {"报销", 0, 0, 1, "买"}, {"短信通道", 0, 0, 0, "买"}}
	build, mix, buy, conflict, names := 0, 0, 0, 0, ""
	for _, s := range rows {
		got := classify(s.d, s.c, s.k)
		switch got {
		case "自建":
			build++
		case "混合":
			mix++
		case "买":
			buy++
		}
		if got != s.rep {
			conflict++
			names += s.n + " "
		}
	}
	fmt.Printf("[3] 价值：自建=%d 混合=%d 买=%d 冲突信号=%d [%s]\n", build, mix, buy, conflict, names[:len(names)-1])

	// [4] 边界：跨边界比例超 60% 判重组。
	cross, total, gate := 4, 5, 60
	ratio := 100 * cross / total
	verdict := "通过"
	if ratio > gate {
		verdict = "需重组"
	}
	fmt.Printf("[4] 边界：跨边界 %d/%d=%d%% 判据=%d%% → %s\n", cross, total, ratio, gate, verdict)
}
