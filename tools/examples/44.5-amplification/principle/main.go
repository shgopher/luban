// 原理版：把三种放大都化成「数数」，每个数字都能用纸笔算出来。
// 不连任何数据库、不读磁盘，只按规则计数。
package main

import (
	"fmt"
	"math"
)

// ---------- 1. 写放大 WA ----------
// 输入：逻辑记录数 n，每条 value 字节数 v，memtable 容量 m（条），fanout f。
// 规则（层级合并 leveled compaction）：
//   - memtable 写满就 flush 成 L0 的一个 SST，初始写一遍全部数据；
//   - 某层文件数达到 f 个，就把这一层全量重写到下一层；
//   - 只剩 1 个文件时停止。
// 写放大 = 物理写字节 / 逻辑写字节。
func writeAmp(n, v, m, f int) (levels int, wa float64) {
	logical := n * v       // 逻辑写：每条记录只算一次
	physical := logical    // L0 flush 先把全部数据写一遍
	files := int(math.Ceil(float64(n) / float64(m)))
	levels = 0
	fmt.Printf("  输入：n=%d 条, value=%d B, memtable=%d 条, fanout=%d\n", n, v, m, f)
	fmt.Printf("  L0: %d 个 SST, 写 %d B（第 1 遍）\n", files, physical)
	for files >= f {
		files = int(math.Ceil(float64(files) / float64(f)))
		physical += logical           // 每合并一层，全部数据重写一遍
		levels++
		fmt.Printf("  L%d: 合并后 %d 个 SST, 重写 %d B（累计 %d B）\n", levels, files, logical, physical)
	}
	wa = float64(physical) / float64(logical)
	fmt.Printf("  物理写 %d B / 逻辑写 %d B => WA = %.2f×（层数=%d）\n", physical, logical, wa, levels)
	return
}

// ---------- 2. 读放大 RA ----------
// 点查一个「不存在」的 key：层级结构里每个层至多有一个 SST 的键范围可能覆盖它，
// 有 L 层就要打开 L 个 SST 的数据块去看。布隆过滤器（bloom filter，判断「这个 key
// 在不在这个 SST」的内存结构）能在内存里先排除绝大多数，只有误判才真的读盘。
// fp 是布隆误判率（这里用 1%，是典型量级假设，不是实测）。
func readAmp(levels, queries int, fp float64) {
	noBloom := queries * levels                       // 无布隆：每个查询打开 L 个数据块
	withBloom := float64(noBloom) * fp                // 有布隆：只有误判才读盘
	fmt.Printf("  输入：层数 L=%d, 点查 %d 次（key 不存在）, 布隆误判率 fp=%.0f%%\n", levels, queries, fp*100)
	fmt.Printf("  无布隆：%d × %d = %d 次数据块读取 => RA=%.2f 块/查询\n", queries, levels, noBloom, float64(noBloom)/float64(queries))
	fmt.Printf("  有布隆：%d × %.0f%% = %.0f 次数据块读取 => RA=%.2f 块/查询\n", noBloom, fp*100, withBloom, withBloom/float64(queries))
	fmt.Printf("  布隆省下 %.0f 次读盘（%.1f%%）\n", float64(noBloom)-withBloom, (1-withBloom/float64(noBloom))*100)
}

// ---------- 3. 空间放大 SA ----------
// 同一批 key 被覆盖写 u 次还没合并时，磁盘上同时躺着 u+1 个版本；
// 删除 d 个 key 会留下墓碑（tombstone，标记「这个 key 已删」的记录，各 t 字节），
// 也要等合并才真正清掉。逻辑数据量只算存活的 key。
func spaceAmp(n, v, u, d, t int) {
	logical := (n - d) * v                            // 存活 key 的真实数据
	versions := n * (1 + u)                           // 每 key 有 u+1 个版本
	physical := versions*v + d*t                      // 旧版本 + 墓碑都占盘
	sa := float64(physical) / float64(logical)
	fmt.Printf("  输入：n=%d key, value=%d B, 覆盖写 %d 次, 删除 %d 个（墓碑 %d B）\n", n, v, u, d, t)
	fmt.Printf("  逻辑（存活）= (%d-%d)×%d = %d B\n", n, d, v, logical)
	fmt.Printf("  物理 = %d 版本×%d B + %d 墓碑×%d B = %d B\n", versions, v, d, t, physical)
	fmt.Printf("  SA = %d / %d = %.2f×\n", physical, logical, sa)
}

func main() {
	fmt.Println("===== 1. 写放大：fanout 小 -> 层多 -> WA 高 =====")
	l4, wa4 := writeAmp(1000, 100, 100, 2)
	fmt.Println()
	fmt.Println("===== 2. 写放大：fanout 大 -> 层少 -> WA 低 =====")
	_, wa10 := writeAmp(1000, 100, 100, 10)
	fmt.Printf("  对比：fanout=2 时 WA=%.2f×，fanout=10 时 WA=%.2f×\n", wa4, wa10)
	fmt.Println()
	fmt.Println("===== 3. 读放大：布隆过滤器省掉随机读盘 =====")
	readAmp(l4, 1000, 0.01)
	fmt.Println()
	fmt.Println("===== 4. 空间放大：旧版本 + 墓碑 =====")
	spaceAmp(1000, 100, 3, 0, 20)
	fmt.Println("  -- 再加入删除 --")
	spaceAmp(1000, 100, 3, 200, 20)
}
