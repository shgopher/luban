package main

// 45.3 原理层：不用装 Elasticsearch，只用算术把「分片数 / 副本数 / refresh 间隔」
// 这三个数字的代价算出来。所有公式都是上界估计，正文里有它和生产层实测的对账。
//
//   cd code && go run .

import (
	"fmt"
	"math"
)

const (
	docs        = 500_000_000 // 5 亿文档：一个中型商品 + 内容库的三年量
	writePerSec = 2_000       // 写入 QPS（每秒新增/更新的文档数）
	shardTarget = 30.0        // 单分片目标大小（GiB），ES 官方经验值是 10–50GB
	mergeFactor = 10.0        // Lucene 默认每层最多 10 段并成 1 段
	secondsDay  = 86400.0
	gib         = 1024.0 * 1024 * 1024
)

func gb(bytes float64) float64 { return bytes / gib }

func main() {
	const bytesPerDoc = 512 // 每文档索引后占用（字节）。本机实测 101，真实商品文档取 512
	fmt.Printf("输入：%g 亿文档 × %d 字节/文档，写入 %d 条/秒，单分片目标 %.0f GiB\n\n",
		docs/1e8, bytesPerDoc, writePerSec, shardTarget)

	primary := float64(docs) * bytesPerDoc
	fmt.Println("== 1. 存储与分片数：先算总量，再除出分片 ==")
	fmt.Printf("主存储 = %g × %d B = %.1f GiB；1 副本 → 总存储 %.1f GiB\n",
		float64(docs), bytesPerDoc, gb(primary), gb(primary)*2)
	need := int(math.Ceil(gb(primary) / shardTarget))
	fmt.Printf("按单分片 %.0f GiB 算，至少要 %d 个主分片（向上取整）\n\n", shardTarget, need)

	fmt.Printf("%-8s %-14s %-8s %-12s %-12s %s\n", "分片数", "单分片(GiB)", "扇出", "归并候选", "段/天(1s)", "判定")
	for _, sh := range []int{1, 4, 8, 16, 32, 64} {
		per := gb(primary) / float64(sh)
		verdict := "合理"
		if per > 50 {
			verdict = "单分片过大：恢复慢、合并重"
		}
		if sh > 32 {
			verdict = "扇出过大：协调节点归并成本高"
		}
		// 归并候选：协调节点要把每个分片的 top-10 拿回来排序，分片越多候选越多
		fmt.Printf("%-8d %-14.1f %-8d %-12d %-10.0f %s\n", sh, per, sh, sh*10, segmentsPerDay(sh, 1), verdict)
	}

	fmt.Println("\n== 2. refresh 间隔：每天产生多少新段 ==")
	fmt.Println("每次 refresh，每个分片最多把内存缓冲刷成 1 个新段；所以段数上界 = 刷新次数 × 分片数")
	fmt.Printf("%-10s %-12s %-14s %-12s %s\n", "refresh", "刷新/天", "新段/天(8 分片)", "合并遍数", "写完多久能搜到")
	for _, iv := range []float64{1, 5, 30, 60} {
		perDay := secondsDay / iv
		segs := perDay * float64(need)
		// 每层 10 段并成 1 段，N 段被重写的遍数约为 log10(N/10)
		passes := math.Log10(segs / mergeFactor)
		if passes < 1 {
			passes = 1
		}
		fmt.Printf("%-10s %-12.0f %-14.0f %-12.1f %.0f 秒\n", fmt.Sprintf("%.0fs", iv), perDay, segs, passes, iv)
	}
	fmt.Println("合并遍数是「同一份数据被重写几次」的估计：段越多，写得越勤，磁盘 IO 越大")
	fmt.Println("注意：它不是「写了 N 遍文档」，而是合并线程把这些段反复读出来再写回去")

	fmt.Println("\n== 3. 副本数：买的是读能力与故障容忍，不是写入能力 ==")
	fmt.Printf("%-10s %-12s %-14s %-12s %s\n", "副本数", "存储倍数", "可承接查询", "容忍挂机", "代价")
	for _, r := range []int{0, 1, 2} {
		note := "节点一挂就读不到这一份"
		if r >= 1 {
			note = fmt.Sprintf("多 %d 份存储 + 同步写开销", r)
		}
		fmt.Printf("%-10d %-12s %-14s %-12s %s\n", r, fmt.Sprintf("%dx", r+1),
			fmt.Sprintf("%dx", r+1), fmt.Sprintf("%d 台", r), note)
	}
	fmt.Println("写入只进主分片，副本是同步复制过去的——所以加副本不会让写入变快，只会更慢一点")

	fmt.Println("\n== 4. 灵敏度：每文档字节是最大的杠杆 ==")
	fmt.Printf("%-16s %-14s %-12s %s\n", "字节/文档", "主存储(GiB)", "建议分片", "备注")
	for _, b := range []int{99, 512, 1024, 2048} {
		p := float64(docs) * float64(b)
		s := int(math.Ceil(gb(p) / shardTarget))
		note := "假设值"
		if b == 99 {
			note = "本机实测（147 字节 JSON 合并后 99 字节）"
		}
		fmt.Printf("%-16s %-14.1f %-12d %s\n", fmt.Sprintf("%d B", b), gb(p), s, note)
	}
	fmt.Println("同一批文档，每文档字节差 20 倍，分片数就差 20 倍——所以「1KB/文档」这种拍脑袋的常数必须实测")
}

func segmentsPerDay(shards int, refreshSec float64) float64 {
	return secondsDay / refreshSec * float64(shards)
}
