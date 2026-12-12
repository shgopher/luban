package main

import (
	"fmt"
	"math"
)

type module struct {
	name string
	reps int
	cpu  float64
}

// 账一：粒度——单体把副本数和规格绑死，算出多买几倍。
func waste() {
	ms := []module{{"web", 10, 0.5}, {"batch", 2, 4}, {"admin", 2, 0.2}}
	maxRep, per := 0, 0.0
	split := 0.0
	for _, m := range ms {
		if m.reps > maxRep {
			maxRep = m.reps
		}
		per += m.cpu
		split += float64(m.reps) * m.cpu
	}
	mono := float64(maxRep) * per
	fmt.Printf("账一 粒度：单体 %.1f 核，拆开 %.1f 核，多买 %.1f 倍\n", mono, split, mono/split)
}

// 账二：失败域——副本要跨可用区放，算冗余系数。
func redundancy() {
	qps, perPod, azs := 900.0, 120.0, 3
	need := int(math.Ceil(qps / perPod))                         // 扛峰值最低要几个可用副本
	total := int(math.Ceil(float64(need) * azs / float64(azs-1))) // 单 AZ 挂掉后还要够用
	total = ((total + azs - 1) / azs) * azs                      // 均分到各 AZ
	left := (total - total/azs) * int(perPod)
	fmt.Printf("账二 失败域：最低 %d 副本，均放 %d 个可用区取 %d 副本，单区挂掉剩 %.0f QPS，冗余系数 %.2f\n",
		need, azs, total, float64(left), float64(total)/float64(need))
}

// 账三：距离——把计算搬到边缘，只有数据也在近处才真的快。
func distance() {
	edge, center := 22.0, 242.0 // 边缘节点、中心节点的有效延迟（毫秒）
	fmt.Printf("账三 距离：数据也在边缘 %.0f ms；仍要回中心的写请求 %.0f ms，省下 %.0f ms 只在前者兑现\n",
		edge, center, center-edge)
}

func main() {
	fmt.Println("第 33 章三笔账（教学模型，输入见正文）")
	waste()
	redundancy()
	distance()
}
