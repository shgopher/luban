// 原理版：把「KV + watch + 租约」压到 100 行以内，看配置、地址、锁、主
// 四种用法怎么共用同一套底座。单进程、纯内存，不装任何组件就能跑。
package main

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

type event struct {
	rev int64
	key string
	val string // 空字符串 = 删除（租约到期）
}

type entry struct {
	val    string
	rev    int64
	token  int64     // 只有锁 / 主这类 key 用：单调递增的 fencing 号
	expire time.Time // 零值 = 不过期（配置）；非零 = 有租约（地址、锁）
}

type store struct {
	mu       sync.Mutex
	rev      int64            // 全局版本号：每变一次加一，历史靠它定位
	seq      int64            // fencing 号：只增不减，旧号永远小于新号
	kv       map[string]entry
	watchers map[string][]chan event
	accepted map[string]int64 // 每个数据 key 最后被接受的号
}

func newStore() *store {
	return &store{
		kv:       map[string]entry{},
		watchers: map[string][]chan event{},
		accepted: map[string]int64{},
	}
}

func (s *store) notifyLocked(e event) {
	for prefix, chans := range s.watchers {
		if !strings.HasPrefix(e.key, prefix) {
			continue
		}
		for _, ch := range chans {
			select {
			case ch <- e:
			default: // 缓冲满了就丢：这正是生产上要处理背压的地方，见 48.5
			}
		}
	}
}

func (s *store) putLocked(key, val string, token int64, expire time.Time) int64 {
	s.rev++
	s.kv[key] = entry{val: val, rev: s.rev, token: token, expire: expire}
	s.notifyLocked(event{rev: s.rev, key: key, val: val})
	return s.rev
}

// Put：写一个不过期的值（配置就是这样）
func (s *store) Put(key, val string) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.putLocked(key, val, 0, time.Time{})
}

// Register：写一个会过期的值（服务发现的实例地址就是这样）
func (s *store) Register(key, val string, ttl time.Duration) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.putLocked(key, val, 0, time.Now().Add(ttl))
}

// Get：读的时候就把过期的当成不存在，读的人不用先删
func (s *store) Get(key string) (entry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.kv[key]
	if ok && !e.expire.IsZero() && time.Now().After(e.expire) {
		return entry{}, false
	}
	return e, ok
}

func (s *store) Watch(prefix string) <-chan event {
	ch := make(chan event, 16)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.watchers[prefix] = append(s.watchers[prefix], ch)
	return ch
}

func (s *store) Count(prefix string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for k := range s.kv {
		if strings.HasPrefix(k, prefix) {
			n++
		}
	}
	return n
}

// Reap：把到期的 key 删掉并通知。真实系统里由租约到期自动触发。
func (s *store) Reap() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var gone []string
	for k, e := range s.kv {
		if !e.expire.IsZero() && time.Now().After(e.expire) {
			delete(s.kv, k)
			s.rev++
			s.notifyLocked(event{rev: s.rev, key: k})
			gone = append(gone, k)
		}
	}
	return gone
}

// Acquire：带租约的 CAS。有人持有且没过期就失败；否则发一个更大的号。
func (s *store) Acquire(lock string, ttl time.Duration) (int64, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e, ok := s.kv[lock]; ok && time.Now().Before(e.expire) {
		return e.token, false
	}
	s.seq++
	s.putLocked(lock, "held", s.seq, time.Now().Add(ttl))
	return s.seq, true
}

// GuardedWrite：存储端的护栏。只接受比上次更大的号，旧持有者写不进来。
func (s *store) GuardedWrite(token int64, key, val string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if token <= s.accepted[key] {
		return fmt.Errorf("被拒：token %d <= 已接受 %d", token, s.accepted[key])
	}
	s.accepted[key] = token
	s.putLocked(key, val, 0, time.Time{})
	return nil
}

type logger struct {
	t0 time.Time
}

func (l *logger) section(title string) { fmt.Printf("\n=== %s ===\n", title) }

// verdict 把 error 翻成一句人话，省得输出里出现 <nil>
func verdict(err error) string {
	if err == nil {
		return "接受"
	}
	return err.Error()
}
func (l *logger) f(format string, args ...any) {
	fmt.Printf("[%6.0fms] %s\n", float64(time.Since(l.t0).Microseconds())/1000.0, fmt.Sprintf(format, args...))
}

func main() {
	log := &logger{t0: time.Now()}
	s := newStore()

	log.section("场景 0：一条 key，两个版本（配置）")
	r1 := s.Put("order/prod/timeout", "500ms")
	r2 := s.Put("order/prod/timeout", "5000ms")
	log.f("写入 v1 → rev %d；写入 v2 → rev %d", r1, r2)
	e, _ := s.Get("order/prod/timeout")
	log.f("读到的只有当前值：%s（rev %d）；旧值 500ms 在这份实现里已被覆盖", e.val, e.rev)

	log.section("场景 1：watch 只推变更")
	ch := s.Watch("order/prod/")
	r3 := s.Put("order/prod/timeout", "800ms")
	ev := <-ch
	log.f("改一次 → 订阅者收到 key=%s rev=%d val=%s；没有轮询，也没有查第二次", ev.key, ev.rev, ev.val)
	log.f("第三次写入 rev %d，和收到的 rev %d 对得上", r3, ev.rev)

	log.section("场景 2：服务发现 = 带过期时间的 key")
	rs := s.Register("svc/order/10.0.0.7:8080", "passing", 2*time.Second)
	log.f("实例注册 rev %d，租约 2s；此刻目录里 %d 条", rs, s.Count("svc/order/"))
	time.Sleep(2200 * time.Millisecond)
	gone := s.Reap()
	log.f("2.2s 后租约到期：Reap 删掉 %d 条（%s），目录里 %d 条", len(gone), gone[0], s.Count("svc/order/"))

	log.section("场景 3：锁 = 带租约的 CAS，fencing = 存储端只认新号")
	tokA, _ := s.Acquire("lock/inventory", 1500*time.Millisecond)
	log.f("A 拿到锁，token=%d（租约 1.5s）", tokA)
	time.Sleep(1700 * time.Millisecond) // A 被 GC 停顿，来不及续约
	s.Reap()
	tokB, _ := s.Acquire("lock/inventory", 1500*time.Millisecond)
	log.f("A 停顿 1.7s，租约过期；B 拿到锁，token=%d", tokB)
	log.f("B 先写 token=%d → %v", tokB, verdict(s.GuardedWrite(tokB, "inventory/1001", "扣 1 件（来自 B）")))
	log.f("A 醒来后补写 token=%d → %v", tokA, verdict(s.GuardedWrite(tokA, "inventory/1001", "扣 1 件（来自 A）")))
	if v, ok := s.Get("inventory/1001"); ok {
		log.f("库存最终值：%s（只扣了一次）", v.val)
	}

	log.section("场景 4：选主 = 同一把锁，把 token 叫任期")
	term1, _ := s.Acquire("leader/settlement", 800*time.Millisecond)
	time.Sleep(1000 * time.Millisecond)
	s.Reap()
	term2, _ := s.Acquire("leader/settlement", 800*time.Millisecond)
	log.f("新任期 term=%d 先写 → %v", term2, verdict(s.GuardedWrite(term2, "settlement/batch-7", "结佣（新主）")))
	log.f("旧任期 term=%d 恢复后补写 → %v", term1, verdict(s.GuardedWrite(term1, "settlement/batch-7", "结佣（旧主）")))

	log.section("小结")
	log.f("一套 store（rev + expire + seq），四种用法；没有一种用法需要自己发明机制")
}
