package main

import (
	"fmt"
	"math"
)

// 三种上线方式的量级假设：100 万用户、10 万物品、64 维向量（每个数 4 字节），
// 每人预存 Top100 结果，排序模型结构为 200 -> 128 -> 64 -> 1。
const (
	users         = 1_000_000
	items         = 100_000
	dim           = 64
	topK          = 100
	bytesPerFloat = 4 // float32 每个占 4 字节
	feat, h1, h2  = 200, 128, 64
)

func mib(bytes float64) float64 { return bytes / 1024 / 1024 }

// 一个 2 维的小例子：3 条历史行为，看两个候选物品各自给它们分多少注意力。
type vec2 [2]float64

var histories = []struct {
	name string
	vec  vec2
}{
	{"买过笔记本", vec2{1, 0}},
	{"买过鼠标", vec2{0, 1}},
	{"买过衣服", vec2{-1, 0}},
}

func dot2(a, b vec2) float64 { return a[0]*b[0] + a[1]*b[1] }

// softmax 把任意实数分数变成和为 1 的权重：先减最大值防溢出，再取 exp 归一化。
func softmax(scores []float64) []float64 {
	max := scores[0]
	for _, s := range scores[1:] {
		if s > max {
			max = s
		}
	}
	sum, out := 0.0, make([]float64, len(scores))
	for i, s := range scores {
		out[i] = math.Exp(s - max)
		sum += out[i]
	}
	for i := range out {
		out[i] /= sum
	}
	return out
}

func attention(candidate vec2) ([]float64, vec2) {
	scores := make([]float64, len(histories))
	for i, h := range histories {
		scores[i] = dot2(h.vec, candidate)
	}
	weights := softmax(scores)
	var weighted vec2
	for i, h := range histories {
		weighted[0] += weights[i] * h.vec[0]
		weighted[1] += weights[i] * h.vec[1]
	}
	return weights, weighted
}

func main() {
	// ---- 三种上线方式的存储与单请求计算量 ----
	aBytes := float64(users * topK * bytesPerFloat)      // A：每人存 Top100 物品 ID
	bUser := float64(users * dim * bytesPerFloat)        // B：用户向量
	bItem := float64(items * dim * bytesPerFloat)        // B：物品向量
	bFlops := float64(items * dim * 2)                   // B：每次请求对全库做内积
	cParams := float64(items*dim + feat*h1 + h1*h2 + h2) // C：物品向量 + 三层 MLP 权重
	cFlops := float64(feat*h1*2 + h1*h2*2 + h2*2)        // C：一次前向推断的乘加

	fmt.Println("=== 三种上线方式的存储与单请求计算量 ===")
	fmt.Printf("%-24s%12s%16s\n", "方式", "常驻存储", "单请求计算量")
	fmt.Printf("%-24s%10.0f MiB%14s\n", "A 预存推荐结果", mib(aBytes), "—")
	fmt.Printf("%-24s%10.0f MiB%12.1f MFLOP\n", "B 预存 Embedding", mib(bUser+bItem), bFlops/1e6)
	fmt.Printf("%-24s%10.1f MiB%12.1f KFLOP\n", "C 端到端推理", mib(cParams*bytesPerFloat), cFlops/1e3)
	fmt.Println()
	fmt.Printf("B 的存储构成：用户侧 %.0f MiB + 物品侧 %.1f MiB\n", mib(bUser), mib(bItem))
	fmt.Printf("B 每次请求与 %d 个物品做 %d 维内积：%.1f MFLOP，单核 10 GFLOPS 约 %.2f ms\n",
		items, dim, bFlops/1e6, bFlops/1e10*1000)
	fmt.Printf("C 的模型参数 %.0f 个（%.2f MiB），单请求 %.1f KFLOP：算力不是瓶颈，取特征和网络往返才是\n",
		cParams, mib(cParams*bytesPerFloat), cFlops/1e3)

	// ---- 注意力：同一组历史，对不同候选给出不同权重 ----
	fmt.Println()
	fmt.Println("=== DIN 式注意力：同一组历史，两个候选拿到不同权重 ===")
	for _, c := range []struct {
		name string
		vec  vec2
	}{{"游戏本", vec2{1, 0}}, {"办公本", vec2{0, 1}}} {
		weights, weighted := attention(c.vec)
		equal := vec2{0, 0}
		for _, h := range histories {
			equal[0] += h.vec[0] / float64(len(histories))
			equal[1] += h.vec[1] / float64(len(histories))
		}
		fmt.Printf("候选 %s（向量 [%.0f,%.0f]）\n", c.name, c.vec[0], c.vec[1])
		fmt.Printf("  注意力权重: %s=%.3f %s=%.3f %s=%.3f\n",
			histories[0].name, weights[0], histories[1].name, weights[1], histories[2].name, weights[2])
		fmt.Printf("  加权结果: [%.3f, %.3f]  等权平均: [%.3f, %.3f]\n",
			weighted[0], weighted[1], equal[0], equal[1])
	}
}
