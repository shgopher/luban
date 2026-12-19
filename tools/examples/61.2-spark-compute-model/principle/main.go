// 原理版：手算 Spark 的窄/宽依赖、stage 数与 shuffle 记录数，不依赖 Spark。
package main

import "fmt"

const (
	total      = 200_000 // 记录总数，和生产版同一组逻辑参数
	keys       = 2_000   // 不同 key 的个数
	partitions = 4       // 输入分区个数
)

func main() {
	perPart := total / partitions // 每个分区 50000 条
	perKey := perPart / keys      // 每个分区里每个 key 出现 25 次

	// 1) 窄依赖链（map/filter）：数据不出分区，没有记录跨网络，整个链 1 个 stage
	narrow := 0

	// 2) groupByKey：每条记录都要按 key 重新分发，100% 走 shuffle，2 个 stage
	groupBy := total

	// 3) reduceByKey：先在分区内把同一 key 的值加成一个局部和（map 端合并），
	//    每个 (分区, key) 只发 1 条，共 4*2000=8000 条
	combine := partitions * keys

	stages := 2 // 两种 key 聚合都是宽依赖：先 shuffle 写，再 reduce 读
	fmt.Printf("数据：%d 条，%d 个 key，%d 个分区（每分区 %d 条，每 key 每分区 %d 条）\n",
		total, keys, partitions, perPart, perKey)
	fmt.Printf("map/filter  : shuffle 记录 %7d，stage %d\n", narrow, 1)
	fmt.Printf("groupByKey  : shuffle 记录 %7d，stage %d\n", groupBy, stages)
	fmt.Printf("reduceByKey : shuffle 记录 %7d，stage %d，缩小 %.1f 倍\n",
		combine, stages, float64(groupBy)/float64(combine))
}
