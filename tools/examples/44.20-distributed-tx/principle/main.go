// 原理版：Percolator 的一句话内核——主键的提交记录就是全局决定。
// go run main.go 即可运行，不依赖任何外部组件。
package main

import (
	"fmt"
	"time"
)

const lockTTL = 5 * time.Second

type lock struct {
	txn, primary string
	writtenAt    time.Time
}

type commit struct {
	ts    int64
	value string
}

type store struct {
	data   map[string]string // 临时值：prewrite 写入，提交后才对外可见
	locks  map[string]lock   // 锁：key -> 谁在写、主键是谁
	commit map[string]commit // 提交记录：key -> 提交时间戳与值
}

func newStore() *store {
	return &store{map[string]string{}, map[string]lock{}, map[string]commit{}}
}

// prewrite：先把值写到 data，给每个 key 挂锁；不产生任何对外可见的效果。
func (s *store) prewrite(txn, primary string, kv map[string]string, now time.Time) bool {
	for k := range kv {
		if _, busy := s.locks[k]; busy {
			return false // 写写冲突：有人还没决定
		}
		if _, done := s.commit[k]; done {
			return false // 简化：本演示不允许覆盖已提交版本
		}
	}
	for k, v := range kv {
		s.locks[k] = lock{txn, primary, now}
		s.data[k] = v
	}
	return true
}

// commitPrimary：整个事务唯一的“决定点”。写提交记录 + 删主键锁，一步完成。
func (s *store) commitPrimary(txn, primary string, ts int64) {
	if l, ok := s.locks[primary]; ok && l.txn == txn {
		s.commit[primary] = commit{ts, s.data[primary]}
		delete(s.locks, primary)
	}
}

// rollback：写者自己决定放弃时，先删锁，临时值也随之作废。
func (s *store) rollback(txn string) {
	for key, lk := range s.locks {
		if lk.txn == txn {
			delete(s.locks, key)
			delete(s.data, key)
		}
	}
}

// get：读者遇到锁时，去主键查决定；主键提交就前滚，主键锁过期就回滚。
func (s *store) get(k string, readTS int64, now time.Time) (string, error) {
	for attempts := 0; attempts < len(s.locks)+1; attempts++ {
		l, busy := s.locks[k]
		if !busy {
			break
		}
		p := l.primary
		if pl, locked := s.locks[p]; locked {
			if now.Sub(pl.writtenAt) < lockTTL {
				return "", fmt.Errorf("%s 被 %s 锁住，主键决定未出（未过期）", k, pl.txn)
			}
			for key, lk := range s.locks {
				if lk.txn == pl.txn {
					delete(s.locks, key) // 锁过期：回滚整笔事务
					delete(s.data, key)
				}
			}
			continue
		}
		if rec, ok := s.commit[p]; ok { // 主键已提交：前滚每个从键
			for key, lk := range s.locks {
				if lk.txn == l.txn {
					s.commit[key] = commit{rec.ts, s.data[key]}
					delete(s.locks, key)
				}
			}
			continue
		}
		for key, lk := range s.locks { // 主键锁消失又没有提交记录：回滚
			if lk.txn == l.txn {
				delete(s.locks, key)
				delete(s.data, key)
			}
		}
	}
	if rec, ok := s.commit[k]; ok && rec.ts <= readTS {
		return rec.value, nil
	}
	return "<旧值>", nil // 没有提交记录就不暴露 data 里的临时值
}

func main() {
	now := time.Now()
	fmt.Println("=== A：prewrite 后写者主动回滚，临时值绝不能外泄 ===")
	a := newStore()
	a.prewrite("T1", "acct:2", map[string]string{"acct:1": "扣100", "acct:2": "加100"}, now)
	a.rollback("T1")
	v, err := a.get("acct:2", 100, now)
	fmt.Printf("读 acct:2 = %s, err=%v；再读 acct:1 = %s\n", v, err, must(a.get("acct:1", 100, now)))

	fmt.Println("=== B：提交主键后崩溃，从键还没有提交记录 ===")
	b := newStore()
	b.prewrite("T2", "acct:2", map[string]string{"acct:1": "扣100", "acct:2": "加100"}, now)
	b.commitPrimary("T2", "acct:2", 100)
	v, err = b.get("acct:1", 100, now)
	fmt.Printf("读 acct:1 = %s, err=%v（读者替写者补完）；再读 = %s\n", v, err, must(b.get("acct:1", 100, now)))

	fmt.Println("=== C：主键锁未过期，读者必须等 ===")
	c := newStore()
	c.prewrite("T3", "acct:2", map[string]string{"acct:1": "扣100", "acct:2": "加100"}, now)
	v, err = c.get("acct:1", 100, now)
	fmt.Printf("读 acct:1 = %q, err=%v\n", v, err)

	fmt.Println("=== D：锁过期后读者回滚，再读恢复旧值 ===")
	v, err = c.get("acct:1", 100, now.Add(lockTTL+time.Second))
	fmt.Printf("读 acct:1 = %s, err=%v；再读 = %s\n", v, err, must(c.get("acct:1", 100, now)))
}

func must(v string, err error) string {
	if err != nil {
		return "ERR:" + err.Error()
	}
	return v
}
