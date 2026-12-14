// 19.9 原理版：同一批订单，分别用「本地索引」和「全局索引」按 order_no 查。
// 跑法：go run main.go
package main

import (
	"fmt"
	"hash/fnv"
	"sort"
)

const shards = 100

type order struct {
	userID, orderID, version int64
	orderNo                  string
}

type place struct {
	bucket, shard, userID, orderID, version int64
}

type shard struct {
	orders map[int64]order
	local  map[string][]int64 // 本地索引：只认本片，允许同名 order_no
}

func slot(s string) int {
	h := fnv.New64a()
	_, _ = h.Write([]byte(s))
	return int(h.Sum64() % shards)
}

func newShards() []*shard {
	ss := make([]*shard, shards)
	for i := range ss {
		ss[i] = &shard{orders: map[int64]order{}, local: map[string][]int64{}}
	}
	return ss
}

// 本地索引：写入只碰数据所在分片；唯一性只在片内检查。
func putLocal(ss []*shard, o order) {
	s := ss[slot(fmt.Sprint(o.userID))]
	s.orders[o.orderID] = o
	s.local[o.orderNo] = append(s.local[o.orderNo], o.orderID)
}

// 全局索引：order_no 的哈希决定索引桶，与主表分片无关。
func putGlobal(buckets []map[string]place, ss []*shard, o order) error {
	key := slot(o.orderNo)
	if _, exists := buckets[key][o.orderNo]; exists {
		return fmt.Errorf("duplicate order_no %s", o.orderNo)
	}
	buckets[key][o.orderNo] = place{int64(key), int64(slot(fmt.Sprint(o.userID))), o.userID, o.orderID, o.version}
	s := ss[slot(fmt.Sprint(o.userID))]
	s.orders[o.orderID] = o
	return nil
}

func findLocal(ss []*shard, no string) ([]order, int) {
	var out []order
	visited := 0
	for _, s := range ss { // 不知道落在哪片，只能每片都问一次
		visited++
		for _, id := range s.local[no] {
			out = append(out, s.orders[id])
		}
	}
	return out, visited
}

func findGlobal(buckets []map[string]place, ss []*shard, no string) (order, place, bool) {
	p, ok := buckets[slot(no)][no]
	if !ok {
		return order{}, place{}, false
	}
	o, ok := ss[p.shard].orders[p.orderID] // 回表：拿定位去主表确认
	return o, p, ok
}

func findRangeLocal(ss []*shard, lo, hi string) ([]order, int) {
	var out []order
	visited := 0
	for _, s := range ss {
		visited++
		for no, ids := range s.local {
			if no >= lo && no <= hi {
				for _, id := range ids {
					out = append(out, s.orders[id])
				}
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].orderNo < out[j].orderNo })
	return out, visited
}

func findRangeGlobal(buckets []map[string]place, ss []*shard, lo, hi string) []order {
	var out []order // 哈希桶不保序：范围查只能扫全部桶，再排序
	for _, b := range buckets {
		for no, p := range b {
			if no >= lo && no <= hi {
				if o, ok := ss[p.shard].orders[p.orderID]; ok {
					out = append(out, o)
				}
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].orderNo < out[j].orderNo })
	return out
}

func main() {
	orders := []order{
		{1001, 1, 1, "A-1001-01"}, {1001, 2, 1, "A-1001-02"},
		{1001, 3, 1, "B-1001-03"}, {1002, 4, 1, "A-1002-04"},
		{1002, 5, 1, "A-1002-05"}, {1002, 6, 1, "B-1002-06"},
	}
	ss := newShards()
	buckets := make([]map[string]place, shards)
	for i := range buckets {
		buckets[i] = map[string]place{}
	}
	for _, o := range orders {
		putLocal(ss, o)
		if err := putGlobal(buckets, ss, o); err != nil {
			panic(err)
		}
	}
	fmt.Printf("样本：%d 笔订单，%d 个分片；索引按 order_no 精确定位\n", len(orders), shards)

	got, visited := findLocal(ss, "A-1002-05")
	o, p, ok := findGlobal(buckets, ss, "A-1002-05")
	fmt.Printf("点查 A-1002-05：本地扫 %d 片命中 %d 条；全局 1 次索引点查 + 1 次回表命中 %t，落点 shard=%d user_id=%d\n",
		visited, len(got), ok, p.shard, o.userID)

	lo, hi := "A-1001-01", "A-1002-05"
	rg, rv := findRangeLocal(ss, lo, hi)
	rgGlobal := findRangeGlobal(buckets, ss, lo, hi)
	fmt.Printf("范围 %s..%s：本地扫 %d 片归并 %d 条；哈希桶扫 %d 个桶回表 %d 条（结果另行排序）\n",
		lo, hi, rv, len(rg), shards, len(rgGlobal))

	// 找两个落到不同分片的 user_id，验证「片内唯一 ≠ 全局唯一」
	u1, u2 := int64(1), int64(2)
	if slot(fmt.Sprint(u1)) == slot(fmt.Sprint(u2)) {
		u2 = 3
	}
	dup := order{u1, 91, 1, "DUP-1"}
	putLocal(ss, dup)
	dup.userID = u2
	dup.orderID = 92
	putLocal(ss, dup)
	_, visitedDup := findLocal(ss, "DUP-1")
	dup.userID = u1
	err := putGlobal(buckets, ss, dup)
	dup.userID = u2
	dup.orderID = 92
	err2 := putGlobal(buckets, ss, dup)
	g1, g2 := "成功", "成功"
	if err != nil {
		g1 = err.Error()
	}
	if err2 != nil {
		g2 = err2.Error()
	}
	fmt.Printf("唯一约束：本地两次插入 DUP-1 都成功（分片 %d/%d，点查扫 %d 片见 %d 条）；全局第一次 %s，第二次 %s\n",
		slot(fmt.Sprint(u1)), slot(fmt.Sprint(u2)), visitedDup, len(findLocalDup(ss)), g1, g2)

	buckets[slot("GHOST-1")]["GHOST-1"] = place{int64(slot("GHOST-1")), int64(slot("1001")), 1001, 999, 1}
	_, _, exists := findGlobal(buckets, ss, "GHOST-1")
	fmt.Printf("过期索引：GHOST-1 索引存在但主表无记录，回表结果 exists=%t -> 查得到但不存在\n", exists)
}

func findLocalDup(ss []*shard) []order {
	out, _ := findLocal(ss, "DUP-1")
	return out
}
