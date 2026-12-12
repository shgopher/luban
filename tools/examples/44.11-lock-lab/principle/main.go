package main

// 原理版：等待图 + 死锁检测 + 间隙锁，纯 Go，不依赖 MySQL。
// go run main.go 直接跑。模拟“持有者表 + 等待关系表”，
// 每次申请锁时沿等待关系走一圈，看能否回到自己（成环 = 死锁）。
import (
	"fmt"
	"sort"
)

type lockMgr struct {
	holder  map[string]string   // 资源 -> 持有它的事务
	waitFor map[string]string   // 事务 -> 它正在等的事务
	held    map[string][]string // 事务 -> 它持有的资源
}

func newLockMgr() *lockMgr {
	return &lockMgr{
		holder:  map[string]string{},
		waitFor: map[string]string{},
		held:    map[string][]string{},
	}
}

// acquire 申请锁，返回 ok / wait / deadlock。
func (m *lockMgr) acquire(txn, res string) string {
	if h, has := m.holder[res]; has {
		if h == txn {
			return "ok(重入)"
		}
		m.waitFor[txn] = h          // 记一条“txn 等 h”的边
		if m.detectCycle(txn) {     // 加边后成环？
			delete(m.waitFor, txn)  // 撤销这次等待
			return "deadlock"       // 回滚刚加边的这个事务
		}
		return fmt.Sprintf("wait(%s)", h)
	}
	m.holder[res] = txn
	m.held[txn] = append(m.held[txn], res)
	return "ok"
}

// detectCycle：从 start 沿 waitFor 走，看能否回到自己。
func (m *lockMgr) detectCycle(start string) bool {
	seen := map[string]bool{}
	cur := start
	for {
		next, ok := m.waitFor[cur]
		if !ok {
			return false
		}
		if next == start {
			return true
		}
		if seen[next] {
			return false
		}
		seen[next] = true
		cur = next
	}
}

// release 释放一个事务持有的全部锁，并清掉“等它”的等待边。
func (m *lockMgr) release(txn string) {
	for _, r := range m.held[txn] {
		if m.holder[r] == txn {
			delete(m.holder, r)
		}
	}
	delete(m.held, txn)
	for waiter, holder := range m.waitFor {
		if holder == txn {
			delete(m.waitFor, waiter)
		}
	}
}

type gap struct{ lo, hi int }

// gapAllows：判断插入 v 是否落在某条间隙锁 (lo,hi) 内。
func gapAllows(v int, gaps []gap) bool {
	for _, g := range gaps {
		if v > g.lo && v < g.hi {
			return false
		}
	}
	return true
}

func main() {
	m := newLockMgr()
	fmt.Println("=== 加锁序列（两个事务以相反顺序加锁）===")
	steps := []struct{ txn, res string }{
		{"T1", "row:1"}, {"T2", "row:2"},
		{"T1", "row:2"}, {"T2", "row:1"},
	}
	for _, s := range steps {
		r := m.acquire(s.txn, s.res)
		fmt.Printf("%s 请求 X(%s) -> %s\n", s.txn, s.res, r)
		if r == "deadlock" {
			fmt.Println("  检测到环 T1->T2->T1，回滚 T2")
			m.release("T2")
			fmt.Printf("  T2 回滚后 T1 重试 X(row:2) -> %s\n", m.acquire("T1", "row:2"))
		}
	}

	fmt.Println("\n=== 间隙锁：阻止区间内插入 ===")
	gaps := []gap{{10, 30}} // T3 持有间隙锁 (10,30)
	for _, v := range []int{18, 35} {
		if gapAllows(v, gaps) {
			fmt.Printf("插入 %d -> 成功（不在间隙内）\n", v)
		} else {
			fmt.Printf("插入 %d -> 阻塞（落在间隙 (10,30) 内）\n", v)
		}
	}

	fmt.Println("\n=== 当前锁持有情况 ===")
	for txn, rs := range m.held {
		sort.Strings(rs)
		fmt.Printf("%s: %v\n", txn, rs)
	}
}
