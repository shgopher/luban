// 原理版：不装 Kafka、不连网络，只回答两个问题。
//
//	① 同一个 key 永远进同一个分区，为什么分区流量会差十倍？
//	② 分区数从 4 改成 5，为什么大多数 key 会换分区？
//
// 这里的哈希用 FNV-1a，只是为了 30 行内跑完；Kafka 的 Java 客户端用的是
// murmur2，两者算出来的分区号不一样，但"同 key 同分区"和"扩容换映射"这两件事
// 一模一样，生产版会拿真实 Kafka 复核这个差别。
package main

import (
	"fmt"
	"hash/fnv"
)

const (
	nKeys    = 1000 // 业务实体个数（订单、商户、用户……）
	oldParts = 4    // 扩容前的分区数
	newParts = 5    // 扩容后加一个
	hotShare = 0.30 // 最热的那个 key 占全部流量的 30%
)

func part(key string, parts int) int {
	h := fnv.New32a()
	h.Write([]byte(key))
	return int(h.Sum32() % uint32(parts))
}

func main() {
	// ① 造一条"少数实体吃大头"的流量：Zipf 分布，key 0 额外加 30%。
	weight := make([]float64, nKeys)
	sum := 0.0
	for i := range weight {
		weight[i] = 1 / float64(i+1) // 第 i 热的 key，权重 1/(i+1)
		sum += weight[i]
	}
	for i := range weight {
		weight[i] = weight[i] / sum * (1 - hotShare)
	}
	weight[0] += hotShare

	// ② 每个 key 只落一个分区：统计流量占比和 key 条数。
	load := make([]float64, oldParts)
	count := make([]int, oldParts)
	for i := 0; i < nKeys; i++ {
		p := part(fmt.Sprintf("key:%d", i), oldParts)
		load[p] += weight[i]
		count[p]++
	}
	fmt.Printf("=== %d 个 key 落 %d 个分区（key 0 占 %.0f%% 流量）===\n", nKeys, oldParts, hotShare*100)
	fmt.Printf("%-6s %-10s %-8s\n", "分区", "流量占比", "key 数")
	max := 0.0
	for p := 0; p < oldParts; p++ {
		fmt.Printf("%-6d %-10s %-8d\n", p, fmt.Sprintf("%.1f%%", load[p]*100), count[p])
		if load[p] > max {
			max = load[p]
		}
	}
	fmt.Printf("倾斜度 最热/平均 = %.2f（理想值 1.00）；key 数是齐的，流量不齐\n\n", max/(1.0/float64(oldParts)))

	// ③ 扩容：同一个 key 在 4 个和 5 个分区下算出来的落点一样吗？
	moved := 0
	for i := 0; i < nKeys; i++ {
		k := fmt.Sprintf("key:%d", i)
		if part(k, oldParts) != part(k, newParts) {
			moved++
		}
	}
	fmt.Printf("=== 分区 %d -> %d（只加 1 个）===\n", oldParts, newParts)
	fmt.Printf("%d/%d = %.0f%% 的 key 换了分区\n", moved, nKeys, float64(moved)*100/nKeys)
	fmt.Printf("理论值：哈希均匀时约 %d/%d = %.0f%% 的 key 留在原分区，其余换地方\n\n",
		oldParts, oldParts*newParts, float64(oldParts)/float64(oldParts*newParts)*100)

	// ④ 反例：给 key 加随机后缀把流量打散，倾斜没了，顺序也没了。
	spread := make([]float64, oldParts)
	for i := 0; i < nKeys; i++ {
		for r := 0; r < 4; r++ { // 每个 key 造 4 个副本，分散到不同分区
			p := part(fmt.Sprintf("key:%d#%d", i, r), oldParts)
			spread[p] += weight[i] / 4
		}
	}
	fmt.Printf("=== 反例：key 加随机后缀 ===\n")
	for p := 0; p < oldParts; p++ {
		fmt.Printf("分区 %d: %.1f%%\n", p, spread[p]*100)
	}
	fmt.Printf("流量均匀了，但同一个 key 的 4 个副本散在最多 4 个分区上——顺序彻底没了\n")
}
