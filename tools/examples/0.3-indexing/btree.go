package main

import (
	"fmt"
	"sort"
	"strings"
)

// 一个最小 B+ 树：每个节点最多 max 个 key；只做插入、查找、范围扫描，
// 不做删除和并发。真实引擎还要处理页、WAL、锁和崩溃恢复。
type bnode struct {
	leaf bool
	keys []int
	kids []*bnode
	next *bnode // 只有叶子用：指向下一个叶子，范围扫描靠它
}

type btree struct {
	root *bnode
	max  int
}

// ub 返回第一个 > k 的下标：B+ 树的分隔 key 是“右子树的第一个 key”，
// 所以 k 等于分隔 key 时要走右边，不能用 lowerBound。
func ub(keys []int, k int) int {
	return sort.Search(len(keys), func(i int) bool { return keys[i] > k })
}

func newBTree(max int) *btree {
	return &btree{root: &bnode{leaf: true}, max: max}
}

func (t *btree) search(k int) (bool, []string) {
	cur := t.root
	var path []string
	for {
		path = append(path, fmt.Sprintf("%v", cur.keys))
		i := ub(cur.keys, k)
		if cur.leaf {
			j := sort.SearchInts(cur.keys, k) // 叶子里找第一个 >= k
			hit := j < len(cur.keys) && cur.keys[j] == k
			return hit, path
		}
		cur = cur.kids[i]
	}
}

func (t *btree) insert(k int) {
	if hit, _ := t.search(k); hit {
		return
	}
	if len(t.root.keys) == t.max {
		old := t.root
		nr := &bnode{kids: []*bnode{old}}
		t.split(nr, 0)
		t.root = nr
	}
	t.insertNonFull(t.root, k)
}

// split 把父节点 p 的第 i 个孩子一分为二，中间的 key 提到父节点。
func (t *btree) split(p *bnode, i int) {
	c := p.kids[i]
	mid := len(c.keys) / 2
	up := c.keys[mid]
	r := &bnode{leaf: c.leaf}
	if c.leaf {
		// B+ 树：所有 key 都留在叶子里。mid 处的 key 复制一份到父节点做分隔，
		// 它自己留在右叶子的第一个位置，不能从叶子删掉。
		r.keys = append([]int(nil), c.keys[mid:]...)
		c.keys = c.keys[:mid]
		up = r.keys[0]
		r.next = c.next
		c.next = r
	} else {
		r.keys = append([]int(nil), c.keys[mid+1:]...)
		c.keys = c.keys[:mid]
		r.kids = append([]*bnode(nil), c.kids[mid+1:]...)
		c.kids = c.kids[:mid+1]
	}
	p.keys = append(p.keys, 0)
	copy(p.keys[i+1:], p.keys[i:])
	p.keys[i] = up
	p.kids = append(p.kids, nil)
	copy(p.kids[i+2:], p.kids[i+1:])
	p.kids[i+1] = r
}

func (t *btree) insertNonFull(n *bnode, k int) {
	if n.leaf {
		i := sort.SearchInts(n.keys, k)
		n.keys = append(n.keys, 0)
		copy(n.keys[i+1:], n.keys[i:])
		n.keys[i] = k
		return
	}
	i := ub(n.keys, k)
	if len(n.kids[i].keys) == t.max {
		t.split(n, i)
		if k >= n.keys[i] {
			i++
		}
	}
	t.insertNonFull(n.kids[i], k)
}

func (t *btree) firstLeaf(k int) *bnode {
	cur := t.root
	for !cur.leaf {
		i := ub(cur.keys, k)
		cur = cur.kids[i]
	}
	return cur
}

// rangeScan 返回 [lo, hi) 内的 key，沿着叶子链表顺序走。
func (t *btree) rangeScan(lo, hi int) []int {
	var out []int
	for n := t.firstLeaf(lo); n != nil; n = n.next {
		for _, k := range n.keys {
			if k >= hi {
				return out
			}
			if k >= lo {
				out = append(out, k)
			}
		}
	}
	return out
}

func (t *btree) levels() [][]string {
	var out [][]string
	level := []*bnode{t.root}
	for len(level) > 0 {
		var labels []string
		var next []*bnode
		for _, n := range level {
			labels = append(labels, fmt.Sprintf("%v", n.keys))
			next = append(next, n.kids...)
		}
		out = append(out, labels)
		level = next
	}
	return out
}

func (t *btree) leaves() []string {
	var out []string
	for n := t.firstLeaf(-1 << 30); n != nil; n = n.next {
		out = append(out, fmt.Sprintf("%v", n.keys))
	}
	return out
}

func btreeDemo() {
	fmt.Println("== ④ B+ 树：节点最多 3 个 key，只做插入 / 查找 / 范围 ==")
	t := newBTree(3)
	for _, k := range []int{10, 20, 5, 6, 12, 30, 7, 17, 3, 4, 15, 25} {
		t.insert(k)
	}
	for i, lv := range t.levels() {
		fmt.Printf("第 %d 层: %s\n", i+1, strings.Join(lv, "  "))
	}
	fmt.Printf("叶子链表: %s\n", strings.Join(t.leaves(), " -> "))
	hit, path := t.search(7)
	for _, x := range []int{7, 12, 20, 25} {
		hit, path = t.search(x)
		fmt.Printf("查 %d: 命中=%v，路径 %s\n", x, hit, strings.Join(path, " -> "))
	}
	fmt.Printf("范围 [6, 20): %v\n", t.rangeScan(6, 20))
	fmt.Printf("范围 [10, 26): %v\n", t.rangeScan(10, 26))
}
