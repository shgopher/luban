package main

import (
	"fmt"
	"sort"
	"sync"
)

type ver struct {
	commitTS int64
	val      string
}

type store struct {
	mu   sync.Mutex
	data map[string][]ver
	ts   int64
}

func newStore() *store { return &store{data: map[string][]ver{}} }

// 在 ts 时刻提交一个版本
func (s *store) commitAt(writes map[string]string) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ts++
	for k, v := range writes {
		s.data[k] = append(s.data[k], ver{s.ts, v})
	}
	return s.ts
}

// 快照读：只看 commitTS <= snapshot 的最新版本
func (s *store) readAt(k string, snapshot int64) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	vs := s.data[k]
	for i := len(vs) - 1; i >= 0; i-- {
		if vs[i].commitTS <= snapshot {
			return vs[i].val, true
		}
	}
	return "", false
}

// 快照隔离下的提交：写-写冲突检测（first-committer-wins）
func (s *store) commitSI(snapshot int64, writes map[string]string) (int64, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k := range writes {
		for _, v := range s.data[k] {
			if v.commitTS > snapshot {
				return 0, false // 我快照之后有人改过这个 key
			}
		}
	}
	s.ts++
	for k, v := range writes {
		s.data[k] = append(s.data[k], ver{s.ts, v})
	}
	return s.ts, true
}

func main() {
	// ---------- ① 不可重复读：RR 用事务快照，RC 用语句快照 ----------
	s := newStore()
	s.commitAt(map[string]string{"x": "v1"})
	rrSnapshot := s.ts // T1 开始（RR：整个事务用这个快照）
	s.commitAt(map[string]string{"x": "v2"}) // T2 改了并提交
	rr, _ := s.readAt("x", rrSnapshot)
	rc, _ := s.readAt("x", s.ts) // RC：每条语句取“当前已提交”
	fmt.Printf("① 不可重复读   RR 读到 %s，RC 读到 %s（数据库实际是 v2）\n", rr, rc)

	// ---------- ② 幻读：快照读看不到新插入的行 ----------
	s2 := newStore()
	s2.commitAt(map[string]string{"user:1": "a"})
	snap := s2.ts
	s2.commitAt(map[string]string{"user:2": "b"}) // 别的事务插入
	var oldKeys, newKeys []string
	for k := range s2.data {
		if v, ok := s2.readAt(k, snap); ok && v != "" {
			oldKeys = append(oldKeys, k)
		}
		if _, ok := s2.readAt(k, s2.ts); ok {
			newKeys = append(newKeys, k)
		}
	}
	sort.Strings(oldKeys)
	sort.Strings(newKeys)
	fmt.Printf("② 幻读（快照隔离）旧快照看到 %v，当前能看到 %v\n", oldKeys, newKeys)

	// ---------- ③ 写偏斜：两个事务各读各写，SI 不检测 ----------
	s3 := newStore()
	s3.commitAt(map[string]string{"x": "1", "y": "1"})
	snap3 := s3.ts
	// T1：读 y=1，写 x=0
	y1, _ := s3.readAt("y", snap3)
	_, ok1 := s3.commitSI(snap3, map[string]string{"x": "0"})
	// T2：读 x=1（旧快照），写 y=0
	x1, _ := s3.readAt("x", snap3)
	_, ok2 := s3.commitSI(snap3, map[string]string{"y": "0"})
	fx, _ := s3.readAt("x", s3.ts)
	fy, _ := s3.readAt("y", s3.ts)
	fmt.Printf("③ 写偏斜：T1 读到 y=%s 写 x=0（提交=%v），T2 读到 x=%s 写 y=0（提交=%v）\n", y1, ok1, x1, ok2)
	fmt.Printf("   最终 x=%s y=%s —— 两个事务写的是不同的行，SI 的写-写检测抓不到\n", fx, fy)

	// ---------- ④ 丢失更新：两个事务写同一行，第二个被拒 ----------
	s4 := newStore()
	s4.commitAt(map[string]string{"balance": "100"})
	snap4 := s4.ts
	_, okA := s4.commitSI(snap4, map[string]string{"balance": "80"})
	_, okB := s4.commitSI(snap4, map[string]string{"balance": "60"})
	fmt.Printf("④ 丢失更新：先提交者=%v，后提交者=%v（第二个被写-写冲突拒绝）\n", okA, okB)
}
