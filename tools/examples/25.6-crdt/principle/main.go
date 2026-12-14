// 25.6 原理版：状态型 CRDT 的三条合并律，纯标准库、无外部组件。
package main

import (
	"fmt"
	"sort"
	"strings"
)

// GCounter：每个副本只增不减的计数器。
type GCounter struct{ v []int }

func newGCounter(n int) *GCounter { return &GCounter{v: make([]int, n)} }

func (c *GCounter) clone() *GCounter { return &GCounter{v: append([]int(nil), c.v...)} }

func (c *GCounter) inc(rep, delta int) { c.v[rep] += delta }

// merge 逐副本取 max：顺序可换、分批等价、重复无害。
func (c *GCounter) merge(o *GCounter) {
	for i := range c.v {
		if o.v[i] > c.v[i] {
			c.v[i] = o.v[i]
		}
	}
}

func (c *GCounter) value() int {
	s := 0
	for _, x := range c.v {
		s += x
	}
	return s
}

func (c *GCounter) String() string {
	parts := make([]string, len(c.v))
	for i, x := range c.v {
		parts[i] = fmt.Sprintf("R%d=%d", i, x)
	}
	return "[" + strings.Join(parts, " ") + "]"
}

// PNCounter：一个只增计数减去另一个只增计数。
type PNCounter struct{ p, n *GCounter }

func (c *PNCounter) value() int { return c.p.value() - c.n.value() }

// TwoPSet：add 集与 remove 集都只增；删过的元素不能再加回来。
type TwoPSet struct {
	add map[string]bool
	rm  map[string]bool
}

func newTwoPSet() *TwoPSet {
	return &TwoPSet{add: map[string]bool{}, rm: map[string]bool{}}
}

func (s *TwoPSet) addElem(e string) { s.add[e] = true }
func (s *TwoPSet) remove(e string)  { s.rm[e] = true }

func (s *TwoPSet) values() []string {
	var out []string
	for e := range s.add {
		if !s.rm[e] {
			out = append(out, e)
		}
	}
	sort.Strings(out)
	return out
}

// ORSet：每个元素带一组添加时的唯一 tag；删除只拿掉见过的 tag。
type ORSet struct{ tags map[string]map[string]bool }

func newORSet() *ORSet { return &ORSet{tags: map[string]map[string]bool{}} }

func (s *ORSet) add(e, tag string) {
	if s.tags[e] == nil {
		s.tags[e] = map[string]bool{}
	}
	s.tags[e][tag] = true
}

func (s *ORSet) remove(e string, seen []string) {
	for _, tag := range seen {
		delete(s.tags[e], tag)
	}
}

func (s *ORSet) merge(o *ORSet) {
	for e, ts := range o.tags {
		if s.tags[e] == nil {
			s.tags[e] = map[string]bool{}
		}
		for tag := range ts {
			s.tags[e][tag] = true
		}
	}
}

func (s *ORSet) clone() *ORSet {
	c := newORSet()
	c.merge(s)
	return c
}

func (s *ORSet) values() []string {
	var out []string
	for e, ts := range s.tags {
		if len(ts) > 0 {
			out = append(out, e)
		}
	}
	sort.Strings(out)
	return out
}

func (s *ORSet) String() string {
	var parts []string
	for _, e := range s.values() {
		var ts []string
		for tag := range s.tags[e] {
			ts = append(ts, tag)
		}
		sort.Strings(ts)
		parts = append(parts, e+"("+strings.Join(ts, ",")+")")
	}
	return "[" + strings.Join(parts, " ") + "]"
}

// LWWRegister：时间戳大者胜。
type LWWRegister struct {
	value string
	ts    int
}

func (r *LWWRegister) merge(o LWWRegister) {
	if o.ts > r.ts {
		*r = o
	}
}

// MVRegister：并发写都保留，交给应用选。
type MVRegister struct{ vals map[string]bool }

func newMVRegister() *MVRegister { return &MVRegister{vals: map[string]bool{}} }

func (r *MVRegister) merge(o *MVRegister) {
	for v := range o.vals {
		r.vals[v] = true
	}
}

func (r *MVRegister) values() []string {
	var out []string
	for v := range r.vals {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

func permute(a []int, out *[][]int, cur []int, used []bool) {
	if len(cur) == len(a) {
		p := append([]int(nil), cur...)
		*out = append(*out, p)
		return
	}
	for i := range a {
		if used[i] {
			continue
		}
		used[i] = true
		permute(a, out, append(cur, a[i]), used)
		used[i] = false
	}
}

func main() {
	// ① G-Counter：三个副本各加 1、10、2。
	a, b, c := newGCounter(3), newGCounter(3), newGCounter(3)
	a.inc(0, 1)
	b.inc(1, 10)
	c.inc(2, 2)
	fmt.Println("① G-Counter 三个副本：", a, b, c)

	var orders [][]int
	permute([]int{0, 1, 2}, &orders, nil, []bool{false, false, false})
	replicas := []*GCounter{a, b, c}
	seen := map[int]int{}
	for _, ord := range orders {
		acc := newGCounter(3)
		for _, i := range ord {
			acc.merge(replicas[i])
		}
		seen[acc.value()]++
		fmt.Printf("   merge %v -> %s 合计=%d\n", ord, acc, acc.value())
	}
	fmt.Printf("   结果集合：%d 种不同值，", len(seen))
	vals := make([]int, 0, len(seen))
	for v := range seen {
		vals = append(vals, v)
	}
	sort.Ints(vals)
	fmt.Println(vals)
	twice := a.clone()
	twice.merge(b)
	twice.merge(c)
	twice.merge(c)
	fmt.Println("   合并 C 两次：", twice, "合计=", twice.value())

	// ② PN-Counter：P 加 3、N 加 1，值 = 2。
	p, n := newGCounter(2), newGCounter(2)
	p.inc(0, 3)
	n.inc(1, 1)
	fmt.Printf("② PN-Counter：P=%s N=%s 值=%d-%d=%d\n", p, n, p.value(), n.value(), (&PNCounter{p: p, n: n}).value())

	// ③ 2P-Set：加 x、删 x、再加 x 仍然不可见。
	two := newTwoPSet()
	two.addElem("x")
	two.remove("x")
	two.addElem("x")
	fmt.Printf("③ 2P-Set 加 x→删 x→再加 x：可见=%v\n", two.values())

	// ④ OR-Set：A 加 x/y；B 加 x 且删掉见过的 A 的 tag。
	A := newORSet()
	A.add("x", "a1")
	A.add("y", "a2")
	B := newORSet()
	B.add("x", "b1")
	B.remove("x", []string{"a1"})
	fmt.Println("④ OR-Set A =", A, " B =", B)
	ab := A.clone()
	ab.merge(B)
	ba := B.clone()
	ba.merge(A)
	aba := ab.clone()
	aba.merge(B)
	fmt.Println("   A∪B =", ab)
	fmt.Println("   B∪A =", ba)
	fmt.Println("   (A∪B)∪B =", aba, "（与 A∪B 相同 =", aba.String() == ab.String(), ")")

	// ⑤ 寄存器：LWW 会丢因果更晚的写；MV 保留并发双方。
	lww := LWWRegister{value: "稿A", ts: 1000}
	lww.merge(LWWRegister{value: "稿B", ts: 1020})
	lww.merge(LWWRegister{value: "稿C", ts: 962}) // C 在 B 之后写，但时钟慢 40ms
	fmt.Println("⑤ LWW-Register 最终 =", lww.value, "(时间戳 =", lww.ts, ")")
	mv1, mv2 := newMVRegister(), newMVRegister()
	mv1.vals["稿A"] = true
	mv2.vals["稿B"] = true
	mv1.merge(mv2)
	fmt.Println("   MV-Register 并发保留 =", mv1.values())
}
