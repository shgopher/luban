// 44.28 原理版：不装 MySQL 也能跑的"慢在哪"计数器。
// 同一份 5 万行内存数据，用四种读法各走一遍，比较扫描行数。
package main

import (
	"fmt"
	"math/rand"
	"sort"
	"time"
)

type row struct {
	id   int
	city string
	name string
}

const total = 50000

func main() {
	rows := make([]row, total)
	for i := 0; i < total; i++ {
		cities := []string{"杭州", "苏州", "北京", "上海", "广州"}
		rows[i] = row{i + 1, cities[i%5], fmt.Sprintf("%06d", i)}
	}
	// 模拟 B+ 树叶子：按 (city,name) 排好的主键位置数组。
	leaf := make([]int, total)
	for i := range leaf {
		leaf[i] = i
	}
	sort.Slice(leaf, func(i, j int) bool {
		if rows[leaf[i]].city != rows[leaf[j]].city {
			return rows[leaf[i]].city < rows[leaf[j]].city
		}
		return rows[leaf[i]].name < rows[leaf[j]].name
	})

	// 读法一：点查。全表扫 vs 按下标定位（主键索引）。
	scans := 0
	start := time.Now()
	for _, r := range rows {
		scans++
		if r.id == 4321 {
			break
		}
	}
	full := fmt.Sprintf("全表扫 %d 行 / %v", scans, time.Since(start))
	start = time.Now()
	hit := rows[rows[4320].id-1]
	fmt.Printf("点查 id=4321：%s；主键定位 1 行 / %v（%s）\n", full, time.Since(start), hit.name)

	// 读法二：计数。逐行判可见 vs 预先维护的计数器。
	start = time.Now()
	cnt := 0
	for _, r := range rows {
		if r.city == "杭州" {
			cnt++
		}
	}
	fmt.Printf("COUNT(city='杭州')：逐行算 %d 次 / %v；计数器 1 次 / %d\n", total, time.Since(start), cnt)

	// 读法三：排序。sort_buffer 不够时自己排 vs 顺着有序叶子读够 1000 条。
	start = time.Now()
	picked := make([]row, 0, total)
	for _, r := range rows {
		if r.city == "杭州" {
			picked = append(picked, r)
		}
	}
	sort.Slice(picked, func(i, j int) bool { return picked[i].name < picked[j].name })
	sortCost := time.Since(start)
	start = time.Now()
	ordered := 0
	for _, pos := range leaf {
		if rows[pos].city != "杭州" {
			continue
		}
		ordered++
		if ordered == 1000 {
			break
		}
	}
	fmt.Printf("ORDER BY name LIMIT 1000：filesort 扫 %d 行 / %v；有序索引扫 %d 行 / %v\n",
		len(picked), sortCost, ordered, time.Since(start))

	// 读法四：随机取一条。全表排序 vs 生成一个下标直接取。
	start = time.Now()
	tmp := append([]row(nil), rows...)
	rand.New(rand.NewSource(7)).Shuffle(len(tmp), func(i, j int) { tmp[i], tmp[j] = tmp[j], tmp[i] })
	fmt.Printf("随机 1 条：ORDER BY RAND() 写临时表 %d 行 + 打乱 / %v；", total, time.Since(start))
	start = time.Now()
	y := rand.New(rand.NewSource(11)).Intn(total)
	fmt.Printf("随机下标直接取 1 行 / %v（id=%d）\n", time.Since(start), rows[y].id)
}
