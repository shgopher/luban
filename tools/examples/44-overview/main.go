// 一张很小的订单表，三个变量各换一次：有没有索引、带不带分片键、写要不要同步改索引。
// 目的不是造一个数据库，而是把「读一次动几页、写一次写几遍、一台机撑不住往哪拆」
// 这三句话变成能用手数出来的数字。
//
// 跑法：cd tools/examples/44-overview && go run .
// 这是教学模型：页是内存里的 []row，不是真的 16KB 磁盘页。
// 真实 InnoDB 的 EXPLAIN / Handler_read_* / 页大小，见 raw/remote.txt 和 44.1 / 44.8 / 44.9 的生产版。
package main

import "fmt"

type row struct {
	id   int
	city string
}

// page：4 行装一页。真实 InnoDB 一页 16KB，这里只有 4 行，为了能一眼数完。
type page struct {
	rows []row
}

// table：3 页装 12 行。行 id 落在第 (id-1)/4 页，页内第 (id-1)%4 个。
// index 为 nil 表示「没建索引」。
type table struct {
	pages []page
	index map[int]int // id → 页号
}

func (t *table) scan(id int) (row, int) {
	pagesRead := 0
	for _, p := range t.pages {
		pagesRead++ // 翻进一页就算读一次
		for _, r := range p.rows {
			if r.id == id {
				return r, pagesRead
			}
		}
	}
	return row{}, pagesRead
}

func (t *table) pointGet(id int) (row, int) {
	if t.index == nil {
		return t.scan(id) // 没索引，退化成全表扫
	}
	no := t.index[id]             // 先查索引，拿到页号
	return t.pages[no].rows[id-1-no*4], 1 // 只读那一页
}

// insert 返回「动了几处」：数据页 1 处；有索引再改 1 处索引项。
// 用 append 追到已有页，模拟「页里还有空位」；页满了要分裂是 44.8 的事。
func (t *table) insert(no int, r row) int {
	writes := 1
	t.pages[no].rows = append(t.pages[no].rows, r)
	if t.index != nil {
		t.index[r.id] = no
		writes++
	}
	return writes
}

func main() {
	seed := []page{
		{[]row{{1, "杭州"}, {2, "北京"}, {3, "杭州"}, {4, "上海"}}},
		{[]row{{5, "北京"}, {6, "杭州"}, {7, "上海"}, {8, "北京"}}},
		{[]row{{9, "杭州"}, {10, "上海"}, {11, "北京"}, {12, "杭州"}}},
	}
	// 两张内容一样的表，一张没索引，一张有索引。
	plain := &table{pages: seed}
	indexed := &table{pages: seed, index: map[int]int{1: 0, 2: 0, 3: 0, 4: 0, 5: 1, 6: 1, 7: 1, 8: 1, 9: 2, 10: 2, 11: 2, 12: 2}}

	r1, full := plain.scan(9)
	r2, byIndex := indexed.pointGet(9)
	fmt.Printf("查 id=9：无索引读 %d 页拿到 %s，有索引读 %d 页拿到 %s\n", full, r1.city, byIndex, r2.city)

	wPlain := plain.insert(0, row{13, "杭州"})
	wIndexed := indexed.insert(0, row{13, "杭州"})
	fmt.Printf("写 id=13：无索引动 %d 处，有索引动 %d 处（多出的 1 处是改索引项）\n", wPlain, wIndexed)

	// 分片：3 页拆到 3 台，路由规则 = id % 3。id=9 落在 0 号片。
	shards := []page{
		{[]row{{3, "杭州"}, {6, "杭州"}, {9, "杭州"}, {12, "杭州"}}},
		{[]row{{1, "杭州"}, {4, "上海"}, {7, "上海"}, {10, "上海"}}},
		{[]row{{2, "北京"}, {5, "北京"}, {8, "北京"}, {11, "北京"}}},
	}
	target := 9 % len(shards) // 路由算出来的片号
	withKey := 1              // 带分片键：直接去 target 片
	withoutKey := len(shards) // 不带：每片都得翻一遍
	found := 0
	for _, r := range shards[target].rows {
		if r.id == 9 {
			found++
		}
	}
	fmt.Printf("查 id=9（3 片）：带分片键扫 %d 片找到 %d 行，不带扫 %d 片\n", withKey, found, withoutKey)
}
