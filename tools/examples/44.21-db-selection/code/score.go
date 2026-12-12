// 44.21 原理版：硬约束淘汰 + 加权打分，纯 Go、不需要数据库即可跑。
// 运行：cd tools/examples/44.21-db-selection/code && go run score.go
package main

import (
	"fmt"
	"sort"
)

// 六个维度按固定顺序打分，1 分最弱、5 分最强。
var dims = [6]string{"强一致事务", "水平扩展", "查询灵活", "写入吞吐", "运维成本", "生态成熟"}

type candidate struct {
	name   string
	scores [6]int
}

// 分数是示例用的经验刻度，不是基准测试；真实项目必须用自己 PoC 的数替换。
var candidates = []candidate{
	{"MySQL / PostgreSQL", [6]int{5, 2, 4, 3, 4, 5}},
	{"TiDB", [6]int{5, 5, 4, 4, 2, 4}},
	{"SQLite", [6]int{5, 1, 3, 2, 5, 3}},
	{"Redis", [6]int{2, 3, 2, 5, 4, 5}},
	{"ClickHouse", [6]int{2, 5, 3, 5, 3, 4}},
	{"Elasticsearch", [6]int{1, 5, 5, 3, 3, 4}},
}

type scenario struct {
	name    string
	weights [6]float64
	min     [6]int // 对应维度的最低分，0 表示不设门槛
	why     string
}

func main() {
	scenarios := []scenario{
		{
			name:    "订单服务（正确：先硬约束）",
			weights: [6]float64{0.30, 0.10, 0.30, 0.10, 0.10, 0.10},
			min:     [6]int{4, 0, 4, 0, 0, 0},
			why:     "多行事务 + 按用户/状态组合查询",
		},
		{
			name:    "内容检索（正确：全文检索当硬约束）",
			weights: [6]float64{0.15, 0.10, 0.35, 0.05, 0.20, 0.15},
			min:     [6]int{0, 0, 5, 0, 0, 0},
			why:     "没有全文检索能力直接出局",
		},
		{
			name:    "内容检索（错误：只加权、不淘汰）",
			weights: [6]float64{0.15, 0.10, 0.35, 0.05, 0.20, 0.15},
			why:     "演示加权如何掩盖刚性需求",
		},
	}

	type row struct {
		name  string
		score float64
	}
	for _, sc := range scenarios {
		fmt.Printf("=== %s ===\n硬约束：%s\n", sc.name, sc.why)
		var kept, out []row
		for _, c := range candidates {
			reason := ""
			for i, need := range sc.min {
				if need > 0 && c.scores[i] < need {
					reason = fmt.Sprintf("%s 需 ≥%d，实际 %d", dims[i], need, c.scores[i])
					break
				}
			}
			if reason != "" {
				out = append(out, row{c.name, 0})
				fmt.Printf("  出局 %-18s %s\n", c.name, reason)
				continue
			}
			s := 0.0
			for i, w := range sc.weights {
				s += w * float64(c.scores[i])
			}
			kept = append(kept, row{c.name, s})
		}
		sort.Slice(kept, func(i, j int) bool { return kept[i].score > kept[j].score })
		fmt.Println("  留下（按加权分排序）：")
		for _, r := range kept {
			fmt.Printf("    %-20s %.2f\n", r.name, r.score)
		}
		fmt.Println()
	}
}
