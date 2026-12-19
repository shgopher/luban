// 74.6 广告检索与排序 · 原理版：纯 Go 标准库。
// 用 9 条在线广告 + 1 条已下架广告，把「倒排索引召回 → 人群包召回 → 向量召回 →
// 合并去重 → 粗排 → 精排（pCTR 模型 + eCPM）→ 校准 → 延迟预算」整条链路算一遍。
package main

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

type ad struct {
	id       string
	terms    []string
	audience string
	bidType  string  // CPC / CPM / CPA
	bid      float64 // 元
	histCTR  float64 // 历史点击率
	pCVR     float64 // 预估转化率（CPA 才用）
	vec      [3]float64
	online   bool
}

var ads = []ad{
	{"ad1", []string{"手机", "数码"}, "A1", "CPC", 0.80, 0.030, 0, [3]float64{0.9, 0.2, 0.1}, true},
	{"ad2", []string{"手机", "学生"}, "A1", "CPC", 0.60, 0.020, 0, [3]float64{0.8, 0.3, 0.1}, true},
	{"ad3", []string{"数码", "配件"}, "A2", "CPM", 12.0, 0.010, 0, [3]float64{0.4, 0.8, 0.1}, true},
	{"ad4", []string{"手机", "游戏"}, "A2", "CPA", 30.0, 0.025, 0.05, [3]float64{0.7, 0.1, 0.3}, true},
	{"ad5", []string{"学生", "文具"}, "A1", "CPC", 0.50, 0.015, 0, [3]float64{0.2, 0.9, 0.2}, true},
	{"ad6", []string{"耳机", "数码"}, "A3", "CPC", 0.70, 0.022, 0, [3]float64{0.5, 0.5, 0.5}, true},
	{"ad7", []string{"手机", "耳机"}, "A3", "CPM", 10.0, 0.012, 0, [3]float64{0.6, 0.2, 0.6}, true},
	{"ad8", []string{"手机", "促销"}, "A2", "CPC", 0.90, 0.008, 0, [3]float64{0.3, 0.3, 0.8}, false}, // 已下架
	{"ad9", []string{"数码", "平板"}, "A4", "CPC", 0.65, 0.018, 0, [3]float64{0.7, 0.4, 0.2}, true},
	{"ad10", []string{"学生", "课程"}, "A4", "CPA", 25.0, 0.030, 0.04, [3]float64{0.2, 0.8, 0.3}, true},
}

func sigmoid(z float64) float64 { return 1 / (1 + math.Exp(-z)) }

func cosine(a, b [3]float64) float64 {
	dot, na, nb := 0.0, 0.0, 0.0
	for i := 0; i < 3; i++ {
		dot += a[i] * b[i]
		na += a[i] * a[i]
		nb += b[i] * b[i]
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

func main() {
	userTerms := []string{"手机", "数码"}
	userAud := "A1"
	userVec := [3]float64{0.9, 0.2, 0.1}

	byID := map[string]ad{}
	for _, a := range ads {
		byID[a.id] = a
	}

	// 1. 倒排索引：term → 在线广告 id 列表（已下架的 ad8 不进索引）
	inv := map[string][]string{}
	for _, a := range ads {
		if !a.online {
			continue
		}
		for _, t := range a.terms {
			inv[t] = append(inv[t], a.id)
		}
	}
	var tokens []string
	for t := range inv {
		tokens = append(tokens, t)
	}
	sort.Strings(tokens)
	fmt.Println("=== 1. 倒排索引（只收在线广告，ad8 已下架不进索引）===")
	for _, t := range tokens {
		fmt.Printf("  %s -> %s\n", t, strings.Join(inv[t], ","))
	}

	// 2. 三路召回
	kwSet := map[string]bool{}
	for _, t := range userTerms {
		for _, id := range inv[t] {
			kwSet[id] = true
		}
	}
	audSet := map[string]bool{}
	for _, a := range ads {
		if a.online && a.audience == userAud {
			audSet[a.id] = true
		}
	}
	type vs struct {
		id  string
		cos float64
	}
	var vecs []vs
	for _, a := range ads {
		if a.online {
			vecs = append(vecs, vs{a.id, cosine(userVec, a.vec)})
		}
	}
	sort.Slice(vecs, func(i, j int) bool {
		if vecs[i].cos == vecs[j].cos {
			return vecs[i].id < vecs[j].id
		}
		return vecs[i].cos > vecs[j].cos
	})
	vecTop := vecs[:2]

	union := map[string]bool{}
	for id := range kwSet {
		union[id] = true
	}
	for id := range audSet {
		union[id] = true
	}
	for _, v := range vecTop {
		union[v.id] = true
	}
	ids := func(m map[string]bool) []string {
		var out []string
		for id := range m {
			out = append(out, id)
		}
		sort.Strings(out)
		return out
	}
	fmt.Println("\n=== 2. 三路召回（用户：terms=手机,数码 aud=A1 vec=[0.9 0.2 0.1]）===")
	fmt.Printf("  倒排关键词召回 %d 条：%s\n", len(kwSet), strings.Join(ids(kwSet), ","))
	fmt.Printf("  人群包 A1 召回 %d 条：%s\n", len(audSet), strings.Join(ids(audSet), ","))
	fmt.Printf("  向量 cosine Top2：%s(%.3f) %s(%.3f)\n", vecTop[0].id, vecTop[0].cos, vecTop[1].id, vecTop[1].cos)
	fmt.Printf("  合并去重后候选 %d 条：%s\n", len(union), strings.Join(ids(union), ","))

	// 3. 粗排：score = 2*词匹配数 + 1*人群命中 + 20*历史CTR
	type ranked struct {
		id    string
		score float64
	}
	coarse := make([]ranked, 0, len(union))
	for id := range union {
		a := byID[id]
		match := 0
		for _, ut := range userTerms {
			for _, at := range a.terms {
				if ut == at {
					match++
				}
			}
		}
		audHit := 0
		if a.audience == userAud {
			audHit = 1
		}
		coarse = append(coarse, ranked{id, 2*float64(match) + float64(audHit) + 20*a.histCTR})
	}
	sort.Slice(coarse, func(i, j int) bool {
		if coarse[i].score == coarse[j].score {
			return coarse[i].id < coarse[j].id
		}
		return coarse[i].score > coarse[j].score
	})
	fmt.Println("\n=== 3. 粗排：2*词匹配 + 1*人群命中 + 20*历史CTR，取前 4 ===")
	for i, r := range coarse {
		mark := ""
		if i == 3 {
			mark = "  ← 截断线"
		}
		fmt.Printf("  %2d %-4s %.2f%s\n", i+1, r.id, r.score, mark)
	}
	short := coarse[:4]

	// 4. 精排：pCTR = sigmoid(-7 + 1.2*词匹配 + 0.6*人群命中 + 30*历史CTR)
	type fine struct {
		id   string
		pctr float64
		ecpm float64
	}
	var fines []fine
	for _, r := range short {
		a := byID[r.id]
		match := 0
		for _, ut := range userTerms {
			for _, at := range a.terms {
				if ut == at {
					match++
				}
			}
		}
		audHit := 0.0
		if a.audience == userAud {
			audHit = 1
		}
		z := -7.0 + 1.2*float64(match) + 0.6*audHit + 30.0*a.histCTR
		p := sigmoid(z)
		var ecpm float64
		switch a.bidType {
		case "CPM":
			ecpm = a.bid
		case "CPC":
			ecpm = a.bid * p * 1000
		case "CPA":
			ecpm = a.bid * p * a.pCVR * 1000
		}
		fines = append(fines, fine{r.id, p, ecpm})
	}
	sort.Slice(fines, func(i, j int) bool {
		if fines[i].ecpm == fines[j].ecpm {
			return fines[i].id < fines[j].id
		}
		return fines[i].ecpm > fines[j].ecpm
	})
	fmt.Println("\n=== 4. 精排：pCTR = sigmoid(-7 + 1.2*词匹配 + 0.6*人群 + 30*历史CTR) ===")
	for i, f := range fines {
		mark := ""
		if i == 0 {
			mark = "  ← 胜出"
		}
		fmt.Printf("  %d %-4s pCTR=%.4f eCPM=%.2f 元%s\n", i+1, f.id, f.pctr, f.ecpm, mark)
	}

	// 4b. 粗排截断检查：把 8 条候选全部精排，看被截掉的有没有本该进前 4 的
	var allFine []fine
	for id := range union {
		a := byID[id]
		match := 0
		for _, ut := range userTerms {
			for _, at := range a.terms {
				if ut == at {
					match++
				}
			}
		}
		audHit := 0.0
		if a.audience == userAud {
			audHit = 1
		}
		p := sigmoid(-7.0 + 1.2*float64(match) + 0.6*audHit + 30.0*a.histCTR)
		var ecpm float64
		switch a.bidType {
		case "CPM":
			ecpm = a.bid
		case "CPC":
			ecpm = a.bid * p * 1000
		case "CPA":
			ecpm = a.bid * p * a.pCVR * 1000
		}
		allFine = append(allFine, fine{id, p, ecpm})
	}
	sort.Slice(allFine, func(i, j int) bool {
		if allFine[i].ecpm == allFine[j].ecpm {
			return allFine[i].id < allFine[j].id
		}
		return allFine[i].ecpm > allFine[j].ecpm
	})
	fmt.Println("\n=== 4b. 粗排截断检查：8 条候选全部精排（看粗排漏了谁）===")
	for i, f := range allFine {
		note := ""
		if i == 1 {
			note = "  ← CPM 固定高价，粗排没算 eCPM 被截掉"
		}
		fmt.Printf("  %d %-4s eCPM=%.2f 元%s\n", i+1, f.id, f.ecpm, note)
	}

	// 5. 校准：近 10000 次曝光模型平均预估 0.040，实际点击 260 → 实际 CTR 0.026
	predAvg, clicks, imps := 0.040, 260, 10000
	actual := float64(clicks) / float64(imps)
	factor := actual / predAvg
	fmt.Println("\n=== 5. pCTR 校准：模型平均预估 0.040 vs 实际 260/10000=0.026 ===")
	fmt.Printf("  校准系数 = %.2f / %.3f = %.2f\n", actual, predAvg, factor)
	cal := fines[0]
	fmt.Printf("  胜出 %s：原始 pCTR %.4f → 校准后 %.4f，eCPM %.2f → %.2f 元\n",
		cal.id, cal.pctr, cal.pctr*factor, cal.ecpm, cal.ecpm*factor)

	// 6. 延迟预算
	stages := []struct {
		name string
		ms   float64
	}{{"召回(倒排+人群+向量并行)", 25}, {"特征读取", 10}, {"粗排", 10}, {"精排 pCTR", 35}, {"网络与渲染", 15}}
	total := 0.0
	fmt.Println("\n=== 6. 延迟预算（P99 100ms）===")
	for _, s := range stages {
		total += s.ms
		fmt.Printf("  %-24s %4.0f ms\n", s.name, s.ms)
	}
	fmt.Printf("  合计 %.0f ms，余量 %.0f ms\n", total, 100-total)
	fmt.Printf("  失败路径：没有倒排索引全表扫 5010 条 → 召回 180ms，总耗时 %.0f ms > 100ms → 用缓存分数降级（精排 35→5）总耗时 %.0f ms\n",
		180+(total-25), 180+(total-25)-30)
}
