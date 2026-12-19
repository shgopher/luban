// 第 63 章 推荐系统 · 概论：八笔账。
// 只用 Go 标准库：输入全部写死在程序里，不读文件、不联网、不取系统时间。
// [4][5] 两笔账沿用 63.4 / 63.5 原理版的固定种子 math/rand，钉死 Go 1.27.1 复现；
// 其余六笔是纯算术，换机器、换 Go 小版本输出一致。
package main

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"strings"
)

func main() {
	fmt.Println(account1Budget())
	fmt.Println(account2Funnel())
	fmt.Println(account3Feature())
	fmt.Println(account4ColdStart())
	fmt.Println(account5EvalAB())
	fmt.Println(account6BiasLoop())
	fmt.Println(account7Feed())
	fmt.Println(account8Serving())
}

// [1] 63.1 推荐系统架构：200ms 端到端预算怎么分、精排涨到 80ms 之后怎么闭合。
func account1Budget() string {
	const gw, feat, net, reserve, modelBudget = 10, 20, 30, 20, 120
	const recall, coarse, fine, rerank = 25, 10, 30, 5
	chain := recall + coarse + fine + rerank       // 70
	left := modelBudget - chain                    // 50
	fine80 := recall + coarse + 80 + rerank        // 120
	left80 := modelBudget - fine80                 // 0
	fine100 := 100 * 4 / 10                        // 100 条 × 0.4ms = 40ms（整数算式，避免浮点）
	chain100 := recall + coarse + fine100 + rerank // 80
	left100 := modelBudget - chain100              // 40
	serial := 25 + 20 + 15 + 10 + 8                // 五路召回串行 78ms
	return fmt.Sprintf("[1] 架构延迟预算：%d=%d+%d+%d+%d+%d；并行召回 %d + 粗排 %d + 精排 %d + 重排 %d = %d，余量 %d（≥ 兜底 %d）；精排 30→80ms → 链路 %d，余量 %d（< %d，超支）；精排候选 200→100 条 × 0.4ms = %dms → 链路 %d，余量 %d（≥ %d，闭合）；五路召回串行 25+20+15+10+8 = %d → 链路 %d > %d，并行取最慢 %d → %d",
		gw+feat+net+reserve+modelBudget, gw, feat, net, reserve, modelBudget,
		recall, coarse, fine, rerank, chain, left, reserve,
		fine80, left80, reserve,
		fine100, chain100, left100, reserve,
		serial, serial+coarse+fine+rerank, modelBudget, recall, chain)
}

// [2] 63.2 召回 / 排序 / 重排：三路各 5 条候选，RRF 融合后做 MMR。
func account2Funnel() string {
	lists := [][]string{
		{"i1", "i2", "i3", "i4", "i5"},   // 协同
		{"i3", "i6", "i1", "i7", "i8"},   // 向量
		{"i9", "i2", "i1", "i10", "i11"}, // 热门
	}
	category := map[string]string{
		"i1": "手机", "i2": "手机", "i3": "手机", "i4": "手机", "i9": "手机",
		"i5": "配件", "i8": "配件", "i10": "配件",
		"i6": "耳机", "i7": "耳机", "i11": "耳机",
	}
	const k = 60
	rel := map[string]float64{}
	for _, list := range lists {
		for rank, id := range list {
			rel[id] += 1 / float64(k+rank+1) // RRF：每一路的贡献是 1/(k+排名)
		}
	}
	ids := make([]string, 0, len(rel))
	for id := range rel {
		ids = append(ids, id)
	}
	// 先按分数从高到低，同分按 item_id 字典序：真实系统也要规定同分怎么破，否则结果会抖
	sort.Slice(ids, func(i, j int) bool {
		if rel[ids[i]] != rel[ids[j]] {
			return rel[ids[i]] > rel[ids[j]]
		}
		return ids[i] < ids[j]
	})
	top := ids[:10]
	head := make([]string, 4)
	for i := 0; i < 4; i++ {
		head[i] = category[top[i]]
	}
	mmr := func(lambda float64) []string {
		selected := make([]string, 0, len(top))
		rest := append([]string(nil), top...)
		for len(selected) < len(top) && len(rest) > 0 {
			best := ""
			bestScore := 0.0
			for _, id := range rest {
				sim := 0.0
				for _, chosen := range selected {
					if category[id] == category[chosen] {
						sim = 1 // 同类算完全相似，跨类算不相似
					}
				}
				score := lambda*rel[id] - (1-lambda)*sim
				if best == "" || score > bestScore || (score == bestScore && id < best) {
					best, bestScore = id, score
				}
			}
			selected = append(selected, best)
			for i, id := range rest {
				if id == best {
					rest = append(rest[:i], rest[i+1:]...)
					break
				}
			}
		}
		return selected
	}
	distinct := func(order []string, n int) int {
		seen := map[string]bool{}
		for i := 0; i < n && i < len(order); i++ {
			seen[category[order[i]]] = true
		}
		return len(seen)
	}
	s07 := mmr(0.7)
	s05 := mmr(0.5)
	return fmt.Sprintf("[2] 召回 / 排序 / 重排：200 万 → 600 → 50 → 10；三路各 5 条 → RRF(k=60) i1=%.6f i3=%.6f i2=%.6f，前 4 位是 %s；MMR λ=0.7 前 3 位 %s(%s)、%s(%s)、%s(%s) → 前 3 位类目数 %d；λ=0.5 仍为 %d（候选池只有 %d 类）",
		rel["i1"], rel["i3"], rel["i2"], strings.Join(head, " "),
		s07[0], category[s07[0]], s07[1], category[s07[1]], s07[2], category[s07[2]],
		distinct(s07, 3), distinct(s05, 3), distinct(top, len(top)))
}

// [3] 63.3 特征与在线服务：50 个特征，串行 → 按来源并行加批量 → 合并下游。
func account3Feature() string {
	const local, kv, down = 10, 30, 10                                      // 本地字段、在线 KV、下游服务
	const tLocal, tKV, tDown = 0.05, 1.20, 8.00                             // 各来源每次往返的毫秒数
	serial := float64(local)*tLocal + float64(kv)*tKV + float64(down)*tDown // 116.5
	batched := math.Max(math.Max(tLocal, tKV), float64(down)*tDown)         // 80.0：源内批量，源间并行
	merged := math.Max(math.Max(tLocal, tKV), tDown)                        // 8.0：下游 10 次并成 1 次
	return fmt.Sprintf("[3] 特征取数：50 个特征串行 10×0.05 + 30×1.20 + 10×8.00 = %.1fms（往返 %d 次）；按来源并行 + 批量 max(0.05, 1.20, 80.00) = %.1fms（往返 %d 次）；把下游 10 次并成 1 次 max(0.05, 1.20, 8.00) = %.1fms（往返 %d 次）",
		serial, local+kv+down, batched, 1+1+down, merged, 3)
}

// [4] 63.4 冷启动：2 万个新物品、2 万次曝光，三种探索策略谁先找到好内容。
const coldImpressions = 20000

type coldArm struct {
	name          string
	trueCTR       float64 // 真实点击率，只有上帝知道；算法只能看到 shown 和 clicks
	shown, clicks int
}

func (a *coldArm) mean() float64 {
	if a.shown == 0 {
		return 0
	}
	return float64(a.clicks) / float64(a.shown)
}

func coldGenArms(n int, seed int64) []*coldArm {
	r := rand.New(rand.NewSource(seed))
	arms := make([]*coldArm, n)
	for i := range arms {
		arms[i] = &coldArm{name: fmt.Sprintf("arm%03d", i+1), trueCTR: 0.01 + r.Float64()*0.19} // 1%–20%
	}
	return arms
}

func coldReset(arms []*coldArm) {
	for _, a := range arms {
		a.shown, a.clicks = 0, 0
	}
}

type coldResult struct {
	name   string
	clicks int
}

func coldRun(nArms int) []coldResult {
	arms := coldGenArms(nArms, 42) // 三种策略面对同一批物品
	r := rand.New(rand.NewSource(7))
	click := func(a *coldArm) int {
		a.shown++
		if r.Float64() < a.trueCTR {
			a.clicks++
			return 1
		}
		return 0
	}
	var results []coldResult

	// ① 随机：每个物品等概率
	coldReset(arms)
	total := 0
	for t := 0; t < coldImpressions; t++ {
		total += click(arms[r.Intn(nArms)])
	}
	results = append(results, coldResult{"随机", total})

	// ② ε-greedy：先每个物品各试一次，之后 90% 选当前均值最高的，10% 随机
	coldReset(arms)
	total = 0
	for i := 0; i < nArms; i++ {
		total += click(arms[i])
	}
	for t := nArms; t < coldImpressions; t++ {
		var pick int
		if r.Float64() < 0.1 {
			pick = r.Intn(nArms)
		} else {
			pick = 0
			for i := 1; i < nArms; i++ {
				if arms[i].mean() > arms[pick].mean() {
					pick = i
				}
			}
		}
		total += click(arms[pick])
	}
	results = append(results, coldResult{"ε-greedy", total})

	// ③ UCB1：先每个物品各试一次，再按 mean + sqrt(2 ln t / n) 选
	coldReset(arms)
	total = 0
	for i := 0; i < nArms; i++ {
		total += click(arms[i])
	}
	for t := nArms; t < coldImpressions; t++ {
		best, bestScore := 0, -1.0
		for i, a := range arms {
			score := a.mean() + math.Sqrt(2*math.Log(float64(t))/float64(a.shown))
			if score > bestScore {
				best, bestScore = i, score
			}
		}
		total += click(arms[best])
	}
	results = append(results, coldResult{"UCB1", total})
	sort.Slice(results, func(i, j int) bool { return results[i].clicks > results[j].clicks })
	return results
}

func account4ColdStart() string {
	var parts []string
	for _, nArms := range []int{10, 100} {
		arms := coldGenArms(nArms, 42)
		bestCTR := 0.0
		for _, a := range arms {
			if a.trueCTR > bestCTR {
				bestCTR = a.trueCTR
			}
		}
		ideal := int(bestCTR * coldImpressions) // 上帝视角的上界：每次都推最好的那个
		results := coldRun(nArms)
		cells := make([]string, 0, 3)
		for _, res := range results {
			cells = append(cells, fmt.Sprintf("%s %d（%.1f%%）", res.name, res.clicks,
				float64(res.clicks)*100/float64(ideal)))
		}
		parts = append(parts, fmt.Sprintf("%d 个新物品（最优真实 CTR %.1f%%）：%s",
			nArms, bestCTR*100, strings.Join(cells, "、")))
	}
	return fmt.Sprintf("[4] 冷启动：2 万次曝光 / %s；%s", parts[0], parts[1])
}

// [5] 63.5 推荐效果评估与 A/B：NDCG@5、样本量、偷看（peeking）对假阳性的影响。
func ndcg(rel []float64, k int) float64 {
	dcg := 0.0
	for i := 0; i < k && i < len(rel); i++ {
		dcg += rel[i] / math.Log2(float64(i+2)) // 第 i 位折损 1/log2(i+2)，第一位不折损
	}
	ideal := append([]float64(nil), rel...)
	sort.Sort(sort.Reverse(sort.Float64Slice(ideal)))
	idcg := 0.0
	for i := 0; i < k && i < len(ideal); i++ {
		idcg += ideal[i] / math.Log2(float64(i+2))
	}
	if idcg == 0 {
		return 0
	}
	return dcg / idcg
}

func sampleSizePerGroup(p, mde, zAlpha, zBeta float64) float64 {
	p2 := p * (1 + mde)
	delta := p2 - p
	return (zAlpha + zBeta) * (zAlpha + zBeta) *
		(p*(1-p) + p2*(1-p2)) / (delta * delta)
}

func twoPropP(x1, n1, x2, n2 float64) float64 {
	p1, p2 := x1/n1, x2/n2
	p := (x1 + x2) / (n1 + n2)
	se := math.Sqrt(p * (1 - p) * (1/n1 + 1/n2))
	if se == 0 {
		return 1
	}
	z := math.Abs(p1-p2) / se
	return math.Erfc(z / math.Sqrt2) // 双尾 p 值（正态近似）
}

func binomDraw(r *rand.Rand, n int, p float64) float64 {
	c := 0
	for i := 0; i < n; i++ {
		if r.Float64() < p {
			c++
		}
	}
	return float64(c)
}

func account5EvalAB() string {
	rel := []float64{3, 2, 3, 0, 1, 2}
	good := []float64{3, 3, 2, 2, 1, 0}
	bad := []float64{0, 1, 3, 2, 3, 2}
	const p, zAlpha, zBeta = 0.02, 1.96, 0.84
	lifts := []float64{0.01, 0.05, 0.10, 0.20}
	sample := make([]string, 0, len(lifts))
	for _, mde := range lifts {
		n := sampleSizePerGroup(p, mde, zAlpha, zBeta)
		sample = append(sample, fmt.Sprintf("%.0f%%→%.0f 人", mde*100, n))
	}
	const dau = 1_000_000
	n05 := sampleSizePerGroup(p, 0.05, zAlpha, zBeta)
	n10 := sampleSizePerGroup(p, 0.10, zAlpha, zBeta)

	const trials, nPerGroup = 2000, 20000
	r := rand.New(rand.NewSource(7))
	fixedSig := 0
	for t := 0; t < trials; t++ {
		x1 := binomDraw(r, nPerGroup, 0.10)
		x2 := binomDraw(r, nPerGroup, 0.10)
		if twoPropP(x1, nPerGroup, x2, nPerGroup) < 0.05 {
			fixedSig++
		}
	}
	r = rand.New(rand.NewSource(7))
	peekSig := 0
	for t := 0; t < trials; t++ {
		var x1, x2, n1, n2 float64
		stopped := false
		for look := 1; look <= 10; look++ {
			x1 += binomDraw(r, nPerGroup/10, 0.10)
			x2 += binomDraw(r, nPerGroup/10, 0.10)
			n1 += nPerGroup / 10
			n2 += nPerGroup / 10
			if twoPropP(x1, n1, x2, n2) < 0.05 {
				peekSig++
				stopped = true
				break
			}
		}
		if !stopped && twoPropP(x1, n1, x2, n2) < 0.05 {
			peekSig++
		}
	}
	return fmt.Sprintf("[5] 评估与 A/B：NDCG@5 理想 %.3f、次优 %.3f、糟糕 %.3f；基线 CTR 2%% 每组样本 %s；DAU %d 万只放 10%% 流量：5%% 提升 %.1f 天、10%% 提升 %.1f 天；A/A 仿真 %d 轮：固定样本假阳性 %.1f%%，每 10%% 偷看一次 %.1f%%",
		ndcg(good, 5), ndcg(rel, 5), ndcg(bad, 5),
		strings.Join(sample, "、"), dau/10000,
		n05/(dau*0.05), n10/(dau*0.05),
		trials, float64(fixedSig)/trials*100, float64(peekSig)/trials*100)
}

// [6] 63.6 偏差与反馈回路：2 个物品、5 轮、每轮 1 万次曝光，按期望值算三种策略。
func account6BiasLoop() string {
	const rounds = 5
	trueCTR := [2]float64{0.10, 0.05} // 0=A（真好内容），1=B
	posFactor := [2]float64{1.0, 0.3} // 第 1 位、第 2 位的位置系数（倾向）
	const impTop, impBottom = 8000.0, 2000.0
	type outcome struct {
		shareA     float64
		estA, estB float64
	}
	run := func(explore float64, ips bool) outcome {
		order := [2]int{1, 0} // 初始：B 第一，A 第二
		var imp [2][2]float64 // [物品][位置]
		var clk [2][2]float64
		score := func(i int) float64 {
			total := imp[i][0] + imp[i][1]
			if total == 0 {
				return 0
			}
			if !ips {
				return (clk[i][0] + clk[i][1]) / total
			}
			return (clk[i][0]/posFactor[0] + clk[i][1]/posFactor[1]) / total
		}
		for rd := 0; rd < rounds; rd++ {
			first, second := order[0], order[1]
			// 正常流量按当前排序，探索流量把两个位置对调
			imp[first][0] += impTop * (1 - explore)
			imp[first][1] += impBottom * explore
			imp[second][0] += impTop * explore
			imp[second][1] += impBottom * (1 - explore)
			clk[first][0] += impTop * (1 - explore) * trueCTR[first] * posFactor[0]
			clk[first][1] += impBottom * explore * trueCTR[first] * posFactor[1]
			clk[second][0] += impTop * explore * trueCTR[second] * posFactor[0]
			clk[second][1] += impBottom * (1 - explore) * trueCTR[second] * posFactor[1]
			if score(0) > score(1) {
				order = [2]int{0, 1}
			} else {
				order = [2]int{1, 0}
			}
		}
		total := imp[0][0] + imp[0][1] + imp[1][0] + imp[1][1]
		return outcome{
			shareA: (imp[0][0] + imp[0][1]) / total * 100,
			estA:   score(0) * 100,
			estB:   score(1) * 100,
		}
	}
	o1 := run(0, false)    // 策略 1：纯日志 CTR，无探索、无 IPS
	o2 := run(0.05, false) // 策略 2：5% 探索但按原始 CTR 排序
	o3 := run(0.05, true)  // 策略 3：5% 探索 + IPS 校正
	return fmt.Sprintf("[6] 偏差与反馈回路：5 轮 × 1 万次曝光（A 真 10%%、B 真 5%%，第 2 位倾向 0.3）：纯日志 A 占 %.1f%%（日志 CTR %.2f%% 对 %.2f%%）；5%% 探索不校正 A 占 %.1f%%（%.2f%% 对 %.2f%%）；5%% 探索 + IPS A 占 %.1f%%（%.2f%% 对 %.2f%%）",
		o1.shareA, o1.estA, o1.estB, o2.shareA, o2.estA, o2.estB, o3.shareA, o3.estA, o3.estB)
}

// [7] 63.7 信息流：扇出写放大、读带宽、推拉阈值各算一笔。
func account7Feed() string {
	const fans, bytesPerRow = 50_000_000, 24
	const bigFans = 120_000_000
	const qps, payload = 100_000, 1024
	return fmt.Sprintf("[7] 信息流：5000 万粉 × 24 B = %.1f GB；1.2 亿行 × 24 B = %.1f GB；10 万 QPS × 1 kB = %.1f MB/s（千兆网卡 125 MB/s）；50 万粉 × 24 B = %.0f MB",
		float64(fans*bytesPerRow)/1e9, float64(bigFans*bytesPerRow)/1e9,
		float64(qps*payload)/1e6, float64(500_000*bytesPerRow)/1e6)
}

// [8] 63.8 推荐模型谱系与上线方式：三种上线方式的账，加一个 DIN 式注意力算例。
func account8Serving() string {
	const users, items, dim = 1_000_000, 100_000, 64
	const topK, bytesPerVal = 100, 4
	const feat, h1, h2 = 200, 128, 64
	const mib = 1024.0 * 1024.0
	aMiB := float64(users*topK*bytesPerVal) / mib
	bUser := float64(users*dim*bytesPerVal) / mib
	bItem := float64(items*dim*bytesPerVal) / mib
	bFlops := float64(items * dim * 2)
	bMs := bFlops / 10e9 * 1000 // 单核按 10 GFLOPS 估
	cParams := items*dim + feat*h1 + h1*h2 + h2
	cMiB := float64(cParams*bytesPerVal) / mib
	cFlops := feat*h1*2 + h1*h2*2 + h2*2
	weights := func(candidate [2]float64) ([]float64, [2]float64) {
		histories := [3][2]float64{{1, 0}, {0, 1}, {-1, 0}} // 买过笔记本、鼠标、衣服
		var scores [3]float64
		maxScore := math.Inf(-1)
		for i, h := range histories {
			scores[i] = h[0]*candidate[0] + h[1]*candidate[1] // 点积当相关度
			if scores[i] > maxScore {
				maxScore = scores[i]
			}
		}
		var ws [3]float64
		sum := 0.0
		for i, s := range scores {
			ws[i] = math.Exp(s - maxScore) // softmax：先把分数变成正数，再归一化
			sum += ws[i]
		}
		var weighted [2]float64
		for i := range ws {
			ws[i] /= sum
			weighted[0] += ws[i] * histories[i][0]
			weighted[1] += ws[i] * histories[i][1]
		}
		return ws[:], weighted
	}
	gameW, gameVec := weights([2]float64{1, 0})     // 候选「游戏本」
	officeW, officeVec := weights([2]float64{0, 1}) // 候选「办公本」
	return fmt.Sprintf("[8] 模型谱系与上线：A 预存 100 万用户 × 100 条 × 4 B = %.0f MiB；B 向量 %.0f MiB + %.1f MiB = %.0f MiB、单请求 %.1f MFLOP、单核 10 GFLOPS 约 %.2fms；C 端到端 %d 参数 = %.2f MiB、单请求 %.1f KFLOP；注意力 游戏本 %.3f/%.3f/%.3f → [%.3f, %.3f]，办公本 %.3f/%.3f/%.3f → [%.3f, %.3f]",
		aMiB, bUser, bItem, bUser+bItem, bFlops/1e6, bMs,
		cParams, cMiB, float64(cFlops)/1e3,
		gameW[0], gameW[1], gameW[2], gameVec[0], gameVec[1],
		officeW[0], officeW[1], officeW[2], officeVec[0], officeVec[1])
}
