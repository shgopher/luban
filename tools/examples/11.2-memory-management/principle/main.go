// 11.2 原理版：固定 x86-64 / 4KiB 页 / 四级页表 / 每级 512 项，不读宿主机页大小。
package main

import "fmt"

const (
	pageSize   = 4 << 10
	entries    = 512
	hugeSize   = 2 << 20
	regionSize = 8 << 20
)

func ceil(a, b int) int { return (a + b - 1) / b }

func main() {
	pages := regionSize / pageSize
	pteTables := ceil(pages, entries)
	small := pages + pteTables + ceil(pteTables, entries) + 1
	hugePages := regionSize / hugeSize
	huge := hugePages + 2

	fmt.Println("model=x86-64 page=4KiB levels=4 entries_per_table=512")
	fmt.Printf("region=8MiB pages=%d pte_tables=%d small_entries=%d\n", pages, pteTables, small)
	fmt.Printf("huge=2MiB huge_pages=%d huge_entries=%d saved=%d\n", hugePages, huge, small-huge)

	// id 相同的就是同一页；kind 0=匿名首次写 1=文件页已缓存 2=文件页要读盘。
	touches := []struct{ id, kind int }{{1, 0}, {1, 0}, {11, 1}, {21, 2}, {2, 0}, {11, 1}, {21, 2}, {22, 2}, {3, 0}, {12, 1}}
	seen := map[int]bool{}
	minor, major, mapped := 0, 0, 0
	for _, t := range touches {
		if seen[t.id] {
			mapped++
			continue
		}
		seen[t.id] = true
		if t.kind == 2 {
			major++
		} else {
			minor++
		}
	}
	fmt.Printf("touches=%d minor=%d major=%d mapped=%d\n", len(touches), minor, major, mapped)
}
