// 62.5 原理版：同一个 key，在 Flink 的 key group 与 Kafka Streams 的
// partition 两种分配方式下，扩并行度时分别落到哪个 task。
// 只依赖 Go 标准库：go run main.go
package main

import (
	"fmt"
	"hash/fnv"
	"sort"
)

type Key struct {
	Name   string
	Events int
}

// 一个明显的热点 key（K1 占 60%），其余是长尾。10 个 key 共 1000 条事件。
var keys = []Key{
	{"K1", 601}, {"K2", 180}, {"K3", 100}, {"K4", 17},
	{"K5", 17}, {"K6", 17}, {"K7", 17}, {"K8", 17}, {"K9", 17}, {"K10", 17},
}

// Flink 里 maxParallelism 是并行度上限，也是 key group 的总数。
// 这里取 8 让手算能对上；Flink 默认是 128。
const maxParallelism = 8

// 模拟用 FNV-1a 32 位哈希；Flink 用 key.hashCode() 再 MurmurHash，
// Kafka 默认分区器用 murmur2。编号会不同，但「同一个 key 永远同一个桶」的规律相同。
func hash(s string) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(s))
	return h.Sum32()
}

// Flink：key -> keyGroup -> subtask。先 mod maxParallelism 得到 key group，
// 再按比例把 key group 分给并行度为 p 的 subtask（Flink 源码 assignKeyGroupToTask 的公式）。
func flinkTask(hv uint32, p int) int {
	kg := int(hv % maxParallelism)
	return kg * p / maxParallelism
}

// Kafka Streams：分区数 = 并行度，key 直接 mod 分区数。
func kafkaPartition(hv uint32, p int) int { return int(hv % uint32(p)) }

func main() {
	fmt.Printf("总事件 %d；Flink maxParallelism=%d；Kafka 分区数 = 并行度\n\n", total(), maxParallelism)
	fmt.Printf("%-4s %-6s %-11s %-3s %-8s %-8s %-8s %-8s\n",
		"key", "events", "hash", "kg", "flink-p2", "flink-p4", "kafka-p2", "kafka-p4")
	for _, k := range keys {
		hv := hash(k.Name)
		fmt.Printf("%-4s %-6d %-11d %-3d %-8d %-8d %-8d %-8d\n",
			k.Name, k.Events, hv, hv%maxParallelism,
			flinkTask(hv, 2), flinkTask(hv, 4), kafkaPartition(hv, 2), kafkaPartition(hv, 4))
	}

	fmt.Println("\n=== 每个 task 的负载（事件数） ===")
	for _, p := range []int{2, 4} {
		fl, kf := map[int]int{}, map[int]int{}
		for _, k := range keys {
			hv := hash(k.Name)
			fl[flinkTask(hv, p)] += k.Events
			kf[kafkaPartition(hv, p)] += k.Events
		}
		fmt.Printf("并行度 %d（Flink）：", p)
		printLoad(fl)
		fmt.Printf("并行度 %d（Kafka）：", p)
		printLoad(kf)
	}

	fmt.Println("\n=== 从 2 扩到 4：哪些 key 换了 task（Flink 公式） ===")
	moved := 0
	for _, k := range keys {
		hv := hash(k.Name)
		a, b := flinkTask(hv, 2), flinkTask(hv, 4)
		if a != b {
			moved++
			fmt.Printf("  %s: task%d -> task%d（%d 条）\n", k.Name, a, b, k.Events)
		}
	}
	fmt.Printf("共 %d/%d 个 key 迁移；K1 仍是单 task 热点（%d 条）\n", moved, len(keys), keys[0].Events)

	fmt.Println("\n结论：keyBy/分区决定状态归属；扩容只搬 key group/partition，不拆单个热 key。")
	fmt.Println("      热点 key 的吞吐上限 = 单个 task/partition 的上限，只能靠加盐/两阶段聚合解决。")
}

func total() int {
	s := 0
	for _, k := range keys {
		s += k.Events
	}
	return s
}

func printLoad(m map[int]int) {
	ids := make([]int, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	for _, id := range ids {
		fmt.Printf("task%d=%d  ", id, m[id])
	}
	fmt.Println()
}