package main

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
)

const impressions = 20000 // 总曝光次数：每展示一次物品算一次曝光

type arm struct {
	name    string
	trueCTR float64 // 真实点击率，只有上帝知道；算法只能看到 shown 和 clicks
	shown   int
	clicks  int
}

func (a *arm) mean() float64 {
	if a.shown == 0 {
		return 0
	}
	return float64(a.clicks) / float64(a.shown)
}

func genArms(n int, seed int64) []*arm {
	r := rand.New(rand.NewSource(seed))
	as := make([]*arm, n)
	for i := range as {
		as[i] = &arm{name: fmt.Sprintf("arm%03d", i+1), trueCTR: 0.01 + r.Float64()*0.19} // 1%–20%
	}
	return as
}

func reset(as []*arm) {
	for _, a := range as {
		a.shown, a.clicks = 0, 0
	}
}

type result struct {
	name   string
	clicks int
}

func run(nArms int) []result {
	as := genArms(nArms, 42) // 所有策略面对同一批物品
	r := rand.New(rand.NewSource(7))
	click := func(a *arm) int {
		a.shown++
		if r.Float64() < a.trueCTR {
			a.clicks++
			return 1
		}
		return 0
	}

	var results []result

	// ① 随机：每个臂等概率
	reset(as)
	total := 0
	for t := 0; t < impressions; t++ {
		total += click(as[r.Intn(nArms)])
	}
	results = append(results, result{"random", total})

	// ② ε-greedy：先每个臂各试一次，之后 90% 选当前均值最高的，10% 随机
	reset(as)
	total = 0
	for i := 0; i < nArms; i++ {
		total += click(as[i])
	}
	for t := nArms; t < impressions; t++ {
		var pick int
		if r.Float64() < 0.1 {
			pick = r.Intn(nArms)
		} else {
			pick = 0
			for i := 1; i < nArms; i++ {
				if as[i].mean() > as[pick].mean() {
					pick = i
				}
			}
		}
		total += click(as[pick])
	}
	results = append(results, result{"eps-greedy(0.1)", total})

	// ③ UCB1：先每个臂各试一次，再按 mean + sqrt(2 ln t / n) 选
	reset(as)
	total = 0
	for i := 0; i < nArms; i++ {
		total += click(as[i])
	}
	for t := nArms; t < impressions; t++ {
		best, bestScore := 0, -1.0
		for i, a := range as {
			score := a.mean() + math.Sqrt(2*math.Log(float64(t))/float64(a.shown))
			if score > bestScore {
				best, bestScore = i, score
			}
		}
		total += click(as[best])
	}
	results = append(results, result{"UCB1", total})
	return results
}

// trace 用 3 个臂、固定 6 步点击结果，把正文里的手算表跑出来。
// 第 1–3 步每个臂各试一次（A 不中、B 中、C 不中），第 4、5 步不中，第 6 步中。
// ε-greedy 的手算只看“利用”分支：假设这 3 步随机数都没落在 10% 的探索里。
func trace() {
	type state struct {
		name          string
		shown, clicks int
	}
	mean := func(x *state) float64 {
		if x.shown == 0 {
			return 0
		}
		return float64(x.clicks) / float64(x.shown)
	}
	outcome := []int{0, 1, 0, 0, 0, 1} // 第 1..6 步的点击结果
	names := []string{"A", "B", "C"}

	fmt.Println("=== 手算对照：3 个臂，前 3 步各曝光一次（A 0/1、B 1/1、C 0/1），第 4、5 步不中，第 6 步中 ===")
	fmt.Printf("%-4s %-11s %-5s %-7s %-7s %-7s %-5s %s\n",
		"step", "strategy", "pick", "mean", "bonus", "score", "click", "after")

	sim := func(strategy string) {
		s := []*state{{name: "A"}, {name: "B"}, {name: "C"}}
		for step := 1; step <= 6; step++ {
			idx, bonus := 0, 0.0
			switch {
			case step <= 3: // 预热：每个臂各曝光一次
				idx = step - 1
			case strategy == "eps-greedy":
				for i := 1; i < len(s); i++ {
					if mean(s[i]) > mean(s[idx]) {
						idx = i
					}
				}
			default: // UCB1：t 是这一步动手之前的总曝光数
				t := step - 1
				best := -1.0
				for i, x := range s {
					b := math.Sqrt(2 * math.Log(float64(t)) / float64(x.shown))
					if mean(x)+b > best {
						best, idx, bonus = mean(x)+b, i, b
					}
				}
			}
			oldMean := mean(s[idx])
			score := oldMean + bonus
			s[idx].shown++
			s[idx].clicks += outcome[step-1]
			fmt.Printf("%-4d %-11s %-5s %-7.3f %-7.3f %-7.3f %-5d %s %d/%d\n",
				step, strategy, names[idx], oldMean, bonus, score,
				outcome[step-1], names[idx], s[idx].clicks, s[idx].shown)
		}
	}
	sim("eps-greedy")
	sim("ucb1")
}

func main() {
	trace()
	fmt.Println()
	for _, nArms := range []int{10, 100} {
		as := genArms(nArms, 42)
		bestCTR := 0.0
		for _, a := range as {
			if a.trueCTR > bestCTR {
				bestCTR = a.trueCTR
			}
		}
		ideal := int(bestCTR * impressions)

		results := run(nArms)
		sort.Slice(results, func(i, j int) bool { return results[i].clicks > results[j].clicks })
		fmt.Printf("=== %d 个新物品、%d 次曝光（最优物品真实 CTR %.1f%%）===\n",
			nArms, impressions, bestCTR*100)
		fmt.Printf("%-18s %-10s %s\n", "策略", "点击", "相对上界")
		for _, r := range results {
			fmt.Printf("%-18s %-10d %.1f%%\n", r.name, r.clicks,
				float64(r.clicks)*100/float64(ideal))
		}
		fmt.Println()
	}
}
