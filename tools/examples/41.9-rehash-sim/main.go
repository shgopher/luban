package main

import (
	"fmt"
	"hash/fnv"
	"time"
)

const (
	n     = 1_000_000 // 要装进来的 key 数
	batch = 100       // 渐进式版每条命令顺带搬的桶数
)

type entry struct {
	k, v string
	next *entry
}

// dict 抄的是 Redis 的两张表：h[0] 旧表、h[1] 新表，reh 表示正在搬迁。
type dict struct {
	h   [2][]*entry
	cnt int // 当前总条数（搬迁只换桶，不改总数）
	idx int // h[0] 里已经搬走的桶数
	reh bool
}

func slot(k string, size int) int {
	h := fnv.New32a()
	h.Write([]byte(k))
	return int(h.Sum32() % uint32(size))
}

func (d *dict) put(i int, k, v string) {
	b := slot(k, len(d.h[i]))
	d.h[i][b] = &entry{k: k, v: v, next: d.h[i][b]} // 撞到同一个桶的 key 串成一条链
}

func (d *dict) get(k string) (string, bool) {
	// 先查旧表、再查新表：搬迁途中一条记录只可能在这两张表的某一张里
	for i := 0; i < 2; i++ {
		if d.h[i] == nil {
			continue
		}
		for e := d.h[i][slot(k, len(d.h[i]))]; e != nil; e = e.next {
			if e.k == k {
				return e.v, true
			}
		}
	}
	return "", false
}

// step 搬 batch 个桶，返回这一趟搬了多少条记录、花了多久
func (d *dict) step() (int, time.Duration) {
	t0 := time.Now()
	moved := 0
	for b := 0; b < batch && d.idx < len(d.h[0]); b++ {
		for e := d.h[0][d.idx]; e != nil; {
			next := e.next
			d.put(1, e.k, e.v) // 搬到新表，按新表的桶数重新算落点
			e = next
			moved++
		}
		d.h[0][d.idx] = nil
		d.idx++
	}
	if d.idx == len(d.h[0]) { // 旧表的桶搬空了：新表转正
		d.h[0], d.h[1] = d.h[1], nil
		d.reh, d.idx = false, 0
	}
	return moved, time.Since(t0)
}

// set 写入一条；oneShot 为真时「触发扩容就一次搬完」，否则每次只搬一小批
func (d *dict) set(k, v string, oneShot bool, alloc *time.Duration) (int, time.Duration) {
	if d.cnt > 0 && d.cnt >= len(d.h[0]) && !d.reh { // 负载因子到 1，扩容
		a0 := time.Now()
		d.h[1] = make([]*entry, len(d.h[0])*2)
		if a := time.Since(a0); a > *alloc {
			*alloc = a
		}
		d.reh, d.idx = true, 0
	}
	moved, mig := 0, time.Duration(0)
	if d.reh {
		steps := 1
		if oneShot {
			steps = 1 << 30 // 一次搬到搬完为止
		}
		for i := 0; i < steps && d.reh; i++ {
			m, cost := d.step()
			moved += m
			mig += cost
		}
	}
	d.cnt++
	if d.reh {
		d.put(1, k, v) // 搬迁期间新写入一律进新表
	} else {
		d.put(0, k, v) // 没在搬迁，或者这一趟正好搬完了
	}
	return moved, mig
}

func run(oneShot bool) (maxMoved int, maxMig, maxAlloc, total time.Duration, allFound bool) {
	d := &dict{h: [2][]*entry{make([]*entry, 1024)}}
	miss := 0
	t0 := time.Now()
	for i := 0; i < n; i++ {
		m, mig := d.set(fmt.Sprintf("k:%d", i), "v", oneShot, &maxAlloc)
		if mig > maxMig {
			maxMig = mig
		}
		if m > maxMoved {
			maxMoved = m
		}
		if i%1000 == 0 { // 搬迁途中抽查：早先写入的 key 此刻可能还在旧表里
			if _, ok := d.get(fmt.Sprintf("k:%d", i/2)); !ok {
				miss++
			}
		}
	}
	total = time.Since(t0)
	allFound = miss == 0
	for i := 0; i < n; i += 7919 { // 全部装完再抽查 127 条
		if _, ok := d.get(fmt.Sprintf("k:%d", i)); !ok {
			allFound = false
		}
	}
	return
}

func main() {
	fmt.Printf("装 %d 条，初始 1024 桶，负载因子到 1 扩容一倍，渐进式每命令搬 %d 个桶\n\n", n, batch)
	fmt.Printf("%-10s %-14s %-16s %-10s\n", "做法", "单命令最多搬", "这条命令的搬迁耗时", "抽查命中")

	m1, p1, a1, t1, ok1 := run(true)
	fmt.Printf("%-10s %-14d %-16v %-10v\n", "一次性", m1, p1.Round(time.Millisecond), ok1)

	m2, p2, a2, t2, ok2 := run(false)
	fmt.Printf("%-10s %-14d %-16v %-10v\n", "渐进式", m2, p2.Round(time.Microsecond), ok2)

	fmt.Printf("\n总耗时：一次性 %v，渐进式 %v（搬的总条数相同）\n", t1.Round(time.Millisecond), t2.Round(time.Millisecond))
	fmt.Printf("单命令搬迁量相差 %d 倍（这个数由输入决定，不随 GC 漂）；按 10000 QPS 算，那条搬迁命令期间排队的请求约 %d 个\n",
		m1/m2, int(p1.Seconds()*10000))
	fmt.Printf("另外，两种做法都要为扩容新分配一张表：最长一次分配 %v vs %v（这笔成本躲不掉）\n",
		a1.Round(time.Microsecond), a2.Round(time.Microsecond))
}
