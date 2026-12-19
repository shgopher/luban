// 原理版：keyset 分页与 offset 分页的差别（纯标准库，go run ./export）。
package main

import "fmt"

type row struct{ id int }

func pageByOffset(rows []row, offset, limit int) []int {
	var out []int
	for i := offset; i < len(rows) && i < offset+limit; i++ {
		out = append(out, rows[i].id)
	}
	return out
}

func pageByKeyset(rows []row, afterID, snapshotMax, limit int) []int {
	var out []int
	for _, r := range rows {
		if r.id > afterID && r.id <= snapshotMax && len(out) < limit {
			out = append(out, r.id)
		}
	}
	return out
}

func main() {
	rows := []row{{-2}, {-1}} // 回填 2 条补录行，id 更小，排在最前
	for id := 1; id <= 12; id++ {
		rows = append(rows, row{id})
	}
	// 已导出 part1(1..5)、part2(6..10)，下一页应覆盖 (10, 12]
	fmt.Printf("offset 跳过前 10 行取 5 行：%v\n", pageByOffset(rows, 10, 5))
	fmt.Printf("keyset id>10 且 id<=12：    %v\n", pageByKeyset(rows, 10, 12, 5))
}
