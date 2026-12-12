// 44.9 原理版：用最少的数字复现「优化器为什么换个计划」。
// 运行：go run cost-model.go
// 这不是 MySQL 的代价模型，只是把「页数 × 顺序读」与「树高 + 匹配行 × 随机读」
// 两条式子写成代码，数字可以手算，用来建立直觉。真实数字见 production/。
package main

import "fmt"

const (
	pages     = 10000 // 全表要读的页数：10 万行 × 约 10 行/页
	height    = 3     // B+ 树高：从根走到叶子要读 3 页
	randomMul = 4.0   // 一次随机读约等于 4 次顺序读
)

func fullScan() float64 { return float64(pages) }
func indexLookup(matched float64) float64 {
	return float64(height) + matched*randomMul // 树高 + 每命中一行回表一次
}

func main() {
	fmt.Println("选择率   匹配行   全表代价   索引代价   谁赢")
	for _, sel := range []float64{0.00001, 0.0001, 0.001, 0.0025, 0.01, 0.1} {
		m := sel * 100000
		f, i := fullScan(), indexLookup(m)
		winner := "索引"
		if f < i {
			winner = "全表"
		}
		fmt.Printf("%6.3f%% %7.0f %10.0f %10.0f   %s\n", sel*100, m, f, i, winner)
	}
	// 手算核对：1000 行时 3 + 1000×4 = 4003 < 10000 → 索引；
	// 2500 行时 3 + 2500×4 = 10003 > 10000 → 全表。翻转点在约 2499 行。
	fmt.Println("\n统计错 50 行、实际 50000 行：")
	fmt.Printf("按估算：3+50×4=%.0f vs 全表 %.0f → 选索引\n", indexLookup(50), fullScan())
	fmt.Printf("按实际：3+50000×4=%.0f vs 全表 %.0f → 索引慢 %.0f 倍\n",
		indexLookup(50000), fullScan(), indexLookup(50000)/fullScan())
}
