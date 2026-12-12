package main

// 生产版：把「变更成本」模型接到一份真实的变更流水上。
// 输入是 raw/changes.csv（由本仓库 git 历史按 ISO 周聚合而来，字段 week,changes）。
// 它回答三个真实问题：
//   1. 过去这段时间，我实际的发布批量 B 是多少（每周变更数）？
//   2. 按这套批量发，每变更成本是多少？
//   3. 有没有一个更省的批量？把 c / p / C0 / k 换成你团队的账，结论会怎么变？

import (
	"encoding/csv"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
)

// costModel 与原理版是同一组公式，字段含义见原理版注释。
type costModel struct {
	c  float64 // 每次发布固定成本
	p  float64 // 单个变更引入失败的概率
	C0 float64 // 失败基线代价
	k  float64 // 每多一个变更，失败代价增加多少
}

func (m costModel) failProb(b int) float64 { return 1 - math.Pow(1-m.p, float64(b)) }
func (m costModel) failCost(b int) float64 { return m.C0 + m.k*float64(b) }

func (m costModel) perChange(b int) float64 {
	return (m.c + m.failProb(b)*m.failCost(b)) / float64(b)
}

// bestBatch 在 [1, cap] 里找每变更成本最低的批量。
func bestBatch(m costModel, cap int) (int, float64) {
	bi, bc := 1, m.perChange(1)
	for b := 1; b <= cap; b++ {
		if c := m.perChange(b); c < bc {
			bi, bc = b, c
		}
	}
	return bi, bc
}

// loadWeekly 读 CSV，返回按周聚合的变更数。缺列 / 非数字 / 空表都会报错。
func loadWeekly(path string) ([]int, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("打开 %s: %w", path, err)
	}
	defer f.Close()

	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("解析 CSV: %w", err)
	}
	if len(rows) < 2 {
		return nil, fmt.Errorf("%s 只有 %d 行，至少需要表头 + 1 行数据", path, len(rows))
	}

	var weekly []int
	for i, row := range rows[1:] {
		if len(row) < 2 {
			return nil, fmt.Errorf("第 %d 行只有 %d 列，需要 week,changes 两列", i+2, len(row))
		}
		n, err := strconv.Atoi(row[1])
		if err != nil {
			return nil, fmt.Errorf("第 %d 行的 changes=%q 不是整数: %w", i+2, row[1], err)
		}
		if n <= 0 {
			return nil, fmt.Errorf("第 %d 行 changes=%d，必须为正数", i+2, n)
		}
		weekly = append(weekly, n)
	}
	return weekly, nil
}

func main() {
	csvPath := "raw/changes.csv"
	if len(os.Args) > 1 {
		csvPath = os.Args[1] // 可退：传自己的流水，不改代码
	}

	weekly, err := loadWeekly(csvPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "读取变更流水失败:", err)
		os.Exit(1)
	}

	// 实际批量：这里用「每周变更数」当发布批量的代理。
	// 真实项目应换成发布系统里「一次发布包含几个变更单」——口径见正文边界段。
	sorted := append([]int(nil), weekly...)
	sort.Ints(sorted)
	sum := 0
	for _, n := range weekly {
		sum += n
	}
	avg := float64(sum) / float64(len(weekly))

	m := costModel{c: 2000, p: 0.02, C0: 100000, k: 5000}
	bStar, cStar := bestBatch(m, 400)

	fmt.Println("【生产版】把成本模型接到真实变更流水")
	fmt.Printf("数据源: %s\n", csvPath)
	fmt.Printf("观测周数=%d  总变更=%d  每周变更数 min=%d 中位=%d max=%d 均值=%.1f\n",
		len(weekly), sum, sorted[0], sorted[len(sorted)/2], sorted[len(sorted)-1], avg)

	fmt.Println("\n【一】按观测到的批量发，每变更成本（选取 min / 中位 / max 三档）")
	fmt.Printf("%-10s %14s %s\n", "批量B", "每变更成本", "相对最优")
	for _, b := range []int{sorted[0], sorted[len(sorted)/2], sorted[len(sorted)-1]} {
		c := m.perChange(b)
		fmt.Printf("%-10d %14.0f 贵 %.0f%%\n", b, c, (c/cStar-1)*100)
	}

	fmt.Printf("\n【二】最优批量 B*=%d，每变更成本 %.0f 元\n", bStar, cStar)
	fmt.Printf("按均值批量 %.0f（取整 %d）发，每变更 %.0f 元\n", avg, int(math.Round(avg)), m.perChange(int(math.Round(avg))))

	fmt.Println("\n【三】敏感度：把回滚成本 k 换成三档，最优批量怎么移")
	fmt.Printf("%-10s %12s %16s\n", "k", "最优批量", "该批量每变更成本")
	for _, k := range []float64{0, 5000, 20000} {
		mm := m
		mm.k = k
		b, c := bestBatch(mm, 400)
		fmt.Printf("%-10.0f %12d %16.0f\n", k, b, c)
	}
}
