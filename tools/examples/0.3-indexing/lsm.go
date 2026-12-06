package main

import (
	"fmt"
	"sort"
	"strings"
)

// 一个最小 LSM 模型：memtable + 多层 SSTable + 全量 compaction。
// 为了把机制看清，SSTable 用内存里的有序切片表示，不写磁盘；
// 真实的 LSM 还要 WAL、布隆过滤器、块缓存、分层 compaction。
type kvPair struct {
	k, v int
}

type sstable struct {
	items []kvPair
}

type lsm struct {
	mem    map[int]int
	tables []sstable // 新表在前：tables[0] 最新
	limit  int
}

func newLSM(limit int) *lsm {
	return &lsm{mem: map[int]int{}, limit: limit}
}

func (l *lsm) put(k, v int) {
	l.mem[k] = v
	if len(l.mem) >= l.limit {
		l.flush()
	}
}

// del 不真删，写一个 tombstone（-1），读的时候才能遮住旧表里的值。
func (l *lsm) del(k int) { l.put(k, -1) }

func (l *lsm) flush() {
	if len(l.mem) == 0 {
		return
	}
	items := make([]kvPair, 0, len(l.mem))
	for k, v := range l.mem {
		items = append(items, kvPair{k, v})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].k < items[j].k })
	l.tables = append([]sstable{{items: items}}, l.tables...)
	l.mem = map[int]int{}
}

func (l *lsm) find(t sstable, k int) (int, bool) {
	i := sort.Search(len(t.items), func(i int) bool { return t.items[i].k >= k })
	if i < len(t.items) && t.items[i].k == k {
		return t.items[i].v, true
	}
	return 0, false
}

func (l *lsm) get(k int) (int, bool) {
	if v, ok := l.mem[k]; ok {
		if v == -1 {
			return 0, false
		}
		return v, true
	}
	for _, t := range l.tables { // 新表 -> 老表
		if v, ok := l.find(t, k); ok {
			if v == -1 {
				return 0, false
			}
			return v, true
		}
	}
	return 0, false
}

func (l *lsm) scan(lo, hi int) []kvPair {
	seen := map[int]int{}
	for k, v := range l.mem {
		seen[k] = v
	}
	for _, t := range l.tables { // 新表优先，老表只补空缺
		for _, p := range t.items {
			if _, ok := seen[p.k]; !ok {
				seen[p.k] = p.v
			}
		}
	}
	var keys []int
	for k, v := range seen {
		if k >= lo && k < hi && v != -1 {
			keys = append(keys, k)
		}
	}
	sort.Ints(keys)
	out := make([]kvPair, 0, len(keys))
	for _, k := range keys {
		out = append(out, kvPair{k, seen[k]})
	}
	return out
}

// compact 把所有表合成一张：新值覆盖旧值，tombstone 在没有更老的值时可以直接丢。
func (l *lsm) compact() {
	merged := map[int]int{}
	for _, t := range l.tables {
		for _, p := range t.items {
			if _, ok := merged[p.k]; !ok {
				merged[p.k] = p.v
			}
		}
	}
	var keys []int
	for k, v := range merged {
		if v != -1 {
			keys = append(keys, k)
		}
	}
	sort.Ints(keys)
	items := make([]kvPair, 0, len(keys))
	for _, k := range keys {
		items = append(items, kvPair{k, merged[k]})
	}
	l.tables = []sstable{{items: items}}
}

func (l *lsm) dump(label string) {
	var mem []string
	for k, v := range l.mem {
		mem = append(mem, fmt.Sprintf("%d:%d", k, v))
	}
	sort.Strings(mem)
	var tabs []string
	for i, t := range l.tables {
		var xs []string
		for _, p := range t.items {
			xs = append(xs, fmt.Sprintf("%d:%d", p.k, p.v))
		}
		tabs = append(tabs, fmt.Sprintf("SSTable%d[%s]", i, strings.Join(xs, " ")))
	}
	fmt.Printf("%s memtable=[%s]\n", label, strings.Join(mem, " "))
	fmt.Printf("  %s\n", strings.Join(tabs, "  "))
}

func lsmDemo() {
	fmt.Println()
	fmt.Println("== ⑤ LSM：内存表 → 刷盘 → 多层读 → compaction ==")
	l := newLSM(3)
	for _, p := range [][2]int{{1, 10}, {2, 20}, {3, 30}} {
		l.put(p[0], p[1])
	}
	l.dump("写 1,2,3 后：")
	for _, p := range [][2]int{{4, 40}, {5, 50}, {6, 60}} {
		l.put(p[0], p[1])
	}
	l.dump("再写 4,5,6 后：")
	l.put(2, 22) // 覆盖旧值
	l.del(3)     // 写 tombstone
	l.put(7, 70) // 触发刷盘
	l.dump("覆盖 2、删除 3、写 7 后：")

	v, ok := l.get(2)
	fmt.Printf("读 2: %d, %v（新表覆盖旧值）\n", v, ok)
	_, ok = l.get(3)
	fmt.Printf("读 3: 命中=%v（被 tombstone 遮住）\n", ok)
	v, ok = l.get(5)
	fmt.Printf("读 5: %d, %v（要翻到更老的 SSTable）\n", v, ok)
	fmt.Printf("范围 [1,8): %v\n", l.scan(1, 8))

	l.compact()
	l.dump("compaction 后：")
	v, ok = l.get(2)
	fmt.Printf("再读 2: %d, %v；再读 3: ", v, ok)
	_, ok = l.get(3)
	fmt.Printf("命中=%v\n", ok)
}
