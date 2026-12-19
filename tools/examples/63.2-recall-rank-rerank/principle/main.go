// 63.2 原理版：三路召回 → RRF 融合 → MMR 重排（同一组 11 个商品）
// 运行：go run .
package main

import (
	"fmt"
	"sort"
)

// 三路召回的结果：itemID 已按各路自己的分数从高到低排好。
// channelNames 固定打印顺序，避免 Go map 遍历顺序随机导致输出不可复现。
var channelNames = []string{"协同", "向量", "热门"}

var channels = map[string][]string{
	"协同": {"i1", "i2", "i3", "i4", "i5"},
	"向量": {"i3", "i6", "i1", "i7", "i8"},
	"热门": {"i9", "i2", "i1", "i10", "i11"},
}

// 物品的类目：重排时用「同类目」近似「内容相似」，让 11 个商品能手工对账。
// 真实系统里相似度通常用向量余弦，不是简单判等。
var category = map[string]string{
	"i1": "手机", "i2": "手机", "i3": "手机", "i4": "手机", "i5": "配件",
	"i6": "耳机", "i7": "耳机", "i8": "配件", "i9": "手机", "i10": "配件", "i11": "耳机",
}

// rrf：score = Σ 1/(k + rank)，rank 从 1 开始。
// 只看「排第几」，不看各路原始分数，所以不用做量纲归一化。
func rrf(k float64) map[string]float64 {
	s := map[string]float64{}
	for _, name := range channelNames {
		for i, id := range channels[name] {
			rank := i + 1
			s[id] += 1 / (k + float64(rank))
		}
	}
	return s
}

func topN(scores map[string]float64, n int) []string {
	type kv struct {
		id string
		s  float64
	}
	list := make([]kv, 0, len(scores))
	for id, s := range scores {
		list = append(list, kv{id, s})
	}
	// 分数相同按 id 字典序升序，保证每次运行结果一致。
	sort.Slice(list, func(i, j int) bool {
		if list[i].s == list[j].s {
			return list[i].id < list[j].id
		}
		return list[i].s > list[j].s
	})
	out := make([]string, 0, n)
	for i := 0; i < n && i < len(list); i++ {
		out = append(out, list[i].id)
	}
	return out
}

// mmr：每步选 score = λ·rel − (1−λ)·maxSim(已选) 最大的那条。
// 这里 maxSim：与已选任一条同类目记 1.0，否则 0。
func mmr(cands []string, rel map[string]float64, lambda float64, n int) []string {
	selected := make([]string, 0, n)
	used := map[string]bool{}
	for len(selected) < n && len(selected) < len(cands) {
		best, bestScore := "", -1e9
		for _, c := range cands {
			if used[c] {
				continue
			}
			maxSim := 0.0
			for _, s := range selected {
				if category[c] == category[s] {
					maxSim = 1.0
				}
			}
			sc := lambda*rel[c] - (1-lambda)*maxSim
			if sc > bestScore {
				best, bestScore = c, sc
			}
		}
		selected = append(selected, best)
		used[best] = true
	}
	return selected
}

func cats(list []string) string {
	s := ""
	for _, id := range list {
		s += category[id] + " "
	}
	return s
}

// 排序示意：单条打分 = 特征 × 权重。真实系统里权重来自训练好的 LR/GBDT/DNN。
type item struct {
	name                string
	ctr, sim, freshness float64
}

func linearScore(x item, wCtr, wSim, wFresh float64) float64 {
	return wCtr*x.ctr + wSim*x.sim + wFresh*x.freshness
}

func main() {
	fmt.Println("=== 排序：线性打分（特征 × 权重） ===")
	items := []item{
		{name: "A", ctr: 0.10, sim: 0.90, freshness: 0},
		{name: "B", ctr: 0.20, sim: 0.50, freshness: 1},
	}
	weights := []struct {
		label           string
		ctr, sim, fresh float64
	}{
		{"基线  ctr=0.5 sim=0.4 fresh=0.1", 0.5, 0.4, 0.1},
		{"推新  ctr=0.2 sim=0.4 fresh=0.4", 0.2, 0.4, 0.4},
	}
	for _, w := range weights {
		fmt.Printf("%s\n", w.label)
		for _, it := range items {
			fmt.Printf("  %s=%.4f", it.name, linearScore(it, w.ctr, w.sim, w.fresh))
		}
		fmt.Println()
	}

	fmt.Println("\n=== 三路召回 ===")
	for _, name := range channelNames {
		fmt.Printf("%-6s %v\n", name, channels[name])
	}

	rel := rrf(60)
	byScore := topN(rel, 10)
	fmt.Println("\n=== RRF 融合后 top10（k=60） ===")
	for _, id := range byScore {
		fmt.Printf("%-4s %.6f\n", id, rel[id])
	}
	fmt.Printf("类目：%s\n", cats(byScore))

	for _, lambda := range []float64{1.0, 0.7, 0.5} {
		out := mmr(byScore, rel, lambda, 10)
		uniq := map[string]bool{}
		for _, id := range out {
			uniq[category[id]] = true
		}
		top3 := map[string]bool{}
		for i := 0; i < 3 && i < len(out); i++ {
			top3[category[out[i]]] = true
		}
		sameAdj := 0
		for i := 1; i < len(out); i++ {
			if category[out[i]] == category[out[i-1]] {
				sameAdj++
			}
		}
		fmt.Printf("\nλ=%.1f：%v\n  类目：%s\n  前3位类目数 %d，相邻同类对 %d，全列表类目数 %d\n",
			lambda, out, cats(out), len(top3), sameAdj, len(uniq))
	}

	// λ=0.7 前 3 步的逐分，供正文手算对账。
	fmt.Println("\n=== λ=0.7 前 3 步：候选得分 ===")
	selected := []string{}
	used := map[string]bool{}
	for step := 1; step <= 3; step++ {
		best, bestScore := "", -1e9
		for _, c := range byScore {
			if used[c] {
				continue
			}
			maxSim := 0.0
			for _, s := range selected {
				if category[c] == category[s] {
					maxSim = 1.0
				}
			}
			sc := 0.7*rel[c] - 0.3*maxSim
			if sc > bestScore {
				best, bestScore = c, sc
			}
		}
		fmt.Printf("第%d步 选 %-4s 得分 %.6f（rel=%.6f）\n", step, best, bestScore, rel[best])
		selected = append(selected, best)
		used[best] = true
	}
}
