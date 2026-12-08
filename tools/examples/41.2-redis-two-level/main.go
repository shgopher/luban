// 41.2 生产版：真实 Redis 做 L2，进程内 LRU 做 L1，Pub/Sub 做失效广播。
//
// 演示两件事：
//  1. 两级缓存真实的命中分布与延迟（L1 ~百纳秒、L2 ~百微秒、DB 20ms）；
//  2. 写后「删 L2 + Pub/Sub 通知所有实例删 L1」；以及广播丢失时 TTL 怎么兜底。
//
// 跑之前先起本地 Redis：
//
//	redis-server --port 6391 --save "" --appendonly no
//	go run .
package main

import (
	"container/list"
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"
)

const (
	addr    = "127.0.0.1:6391"
	channel = "demo:41.2:invalidate"
	l1TTL   = time.Second      // 演示用；生产 1–5s
	l2TTL   = 30 * time.Second // L2 兜底过期
	opTO    = 200 * time.Millisecond
)

// ---------- L1：LRU + TTL ----------

type lruEntry struct {
	key string
	val string
	exp time.Time
}

type Local struct {
	mu    sync.Mutex
	cap   int
	ll    *list.List
	items map[string]*list.Element
}

func NewLocal(capacity int) *Local {
	return &Local{cap: capacity, ll: list.New(), items: map[string]*list.Element{}}
}

func (l *Local) Get(k string) (string, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	el, ok := l.items[k]
	if !ok {
		return "", false
	}
	e := el.Value.(*lruEntry)
	if time.Now().After(e.exp) {
		l.ll.Remove(el)
		delete(l.items, k)
		return "", false
	}
	l.ll.MoveToFront(el)
	return e.val, true
}

func (l *Local) Set(k, v string, ttl time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if el, ok := l.items[k]; ok {
		e := el.Value.(*lruEntry)
		e.val, e.exp = v, time.Now().Add(ttl)
		l.ll.MoveToFront(el)
		return
	}
	for l.ll.Len() >= l.cap {
		back := l.ll.Back()
		l.ll.Remove(back)
		delete(l.items, back.Value.(*lruEntry).key)
	}
	l.items[k] = l.ll.PushFront(&lruEntry{key: k, val: v, exp: time.Now().Add(ttl)})
}

func (l *Local) Del(k string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	el, ok := l.items[k]
	if !ok {
		return false
	}
	l.ll.Remove(el)
	delete(l.items, k)
	return true
}

// ---------- DB：20ms 延迟 ----------

type DB struct {
	mu   sync.Mutex
	m    map[string]string
	gets atomic.Int64
}

func NewDB() *DB { return &DB{m: map[string]string{}} }

func (d *DB) Get(ctx context.Context, k string) (string, error) {
	t := time.NewTimer(20 * time.Millisecond)
	defer t.Stop()
	select {
	case <-t.C:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	d.gets.Add(1)
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.m[k], nil
}

func (d *DB) Set(ctx context.Context, k, v string) error {
	t := time.NewTimer(20 * time.Millisecond)
	defer t.Stop()
	select {
	case <-t.C:
	case <-ctx.Done():
		return ctx.Err()
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.m[k] = v
	return nil
}

// ---------- 一个应用实例：L1 + 共享 Redis ----------

type Node struct {
	name string
	rdb  *redis.Client
	l1   *Local
	db   *DB
	sf   singleflight.Group

	hits1, hits2, dbLoads, invalidations atomic.Int64

	subMu     sync.Mutex
	sub       *redis.PubSub
	subCancel context.CancelFunc
	subDone   chan struct{}
}

func NewNode(ctx context.Context, name string, db *DB) (*Node, error) {
	n := &Node{
		name: name,
		db:   db,
		l1:   NewLocal(1000),
		rdb: redis.NewClient(&redis.Options{
			Addr:         addr,
			PoolSize:     20,
			MinIdleConns: 2,
			DialTimeout:  100 * time.Millisecond,
			ReadTimeout:  50 * time.Millisecond,
			WriteTimeout: 50 * time.Millisecond,
			MaxRetries:   2,
		}),
	}
	if err := n.StartListener(ctx); err != nil {
		return nil, err
	}
	return n, nil
}

// StartListener 订阅失效频道；订阅确认后再返回，避免启动瞬间漏消息。
func (n *Node) StartListener(parent context.Context) error {
	ctx, cancel := context.WithCancel(parent)
	sub := n.rdb.Subscribe(ctx, channel)
	// 等订阅确认，避免启动瞬间漏消息；最多等 2s，避免 Redis 不可用时卡死。
	rctx, rcancel := context.WithTimeout(ctx, 2*time.Second)
	defer rcancel()
	if _, err := sub.Receive(rctx); err != nil {
		cancel()
		return err
	}
	done := make(chan struct{})
	n.subMu.Lock()
	n.sub, n.subCancel, n.subDone = sub, cancel, done
	n.subMu.Unlock()

	go func() {
		defer close(done)
		defer sub.Close()
		for msg := range sub.Channel() {
			if n.l1.Del(msg.Payload) {
				n.invalidations.Add(1)
			}
		}
	}()
	return nil
}

func (n *Node) StopListener() {
	n.subMu.Lock()
	sub, cancel, done := n.sub, n.subCancel, n.subDone
	n.sub, n.subCancel, n.subDone = nil, nil, nil
	n.subMu.Unlock()

	if cancel != nil {
		cancel()
	}
	if sub != nil {
		_ = sub.Close()
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(time.Second):
		}
	}
}

func (n *Node) Get(ctx context.Context, k string) (string, string, error) {
	if v, ok := n.l1.Get(k); ok {
		n.hits1.Add(1)
		return v, "L1", nil
	}

	cctx, cancel := context.WithTimeout(ctx, opTO)
	defer cancel()
	v, err := n.rdb.Get(cctx, k).Result()
	if err == nil {
		n.hits2.Add(1)
		n.l1.Set(k, v, l1TTL)
		return v, "L2", nil
	}
	if !errors.Is(err, redis.Nil) {
		// Redis 故障：记录并降级读库；不要把缓存错误直接抛给调用方
		fmt.Printf("  [warn] %s redis get: %v（降级）\n", n.name, err)
	}

	vv, err, _ := n.sf.Do(k, func() (any, error) {
		bctx, bcancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer bcancel()
		v, err := n.db.Get(bctx, k)
		if err != nil {
			return "", err
		}
		n.dbLoads.Add(1)
		_ = n.rdb.Set(bctx, k, v, l2TTL).Err()
		n.l1.Set(k, v, l1TTL)
		return v, nil
	})
	if err != nil {
		return "", "", err
	}
	return vv.(string), "DB", nil
}

// Set：先写库，再删 L2，最后广播删所有实例的 L1。
func (n *Node) Set(ctx context.Context, k, v string) error {
	if err := n.db.Set(ctx, k, v); err != nil {
		return err
	}
	if err := n.rdb.Del(ctx, k).Err(); err != nil {
		return fmt.Errorf("删 L2 失败: %w", err)
	}
	if err := n.rdb.Publish(ctx, channel, k).Err(); err != nil {
		// 广播失败不阻断写：各实例的 L1 还有 TTL 兜底，但要告警
		return fmt.Errorf("广播失效失败（TTL 兜底）: %w", err)
	}
	return nil
}

func waitInvalidations(n *Node, want int64, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if n.invalidations.Load() >= want {
			return true
		}
		time.Sleep(2 * time.Millisecond)
	}
	return false
}

func main() {
	ctx := context.Background()
	db := NewDB()
	db.m["sku:1"] = "价 99"

	// 两个实例共享同一个 Redis：A、B 各有一份 L1。
	a, err := NewNode(ctx, "A", db)
	if err != nil {
		fmt.Println("启动实例 A 失败:", err)
		os.Exit(1)
	}
	defer a.rdb.Close()
	b, err := NewNode(ctx, "B", db)
	if err != nil {
		fmt.Println("启动实例 B 失败:", err)
		os.Exit(1)
	}
	defer b.rdb.Close()
	defer a.StopListener()
	defer b.StopListener()

	if err := a.rdb.Ping(ctx).Err(); err != nil {
		fmt.Printf("连不上 Redis %s：%v\n先执行 redis-server --port 6391 --save \"\" --appendonly no\n", addr, err)
		os.Exit(1)
	}

	key := "demo:41.2:sku:1"
	_ = a.rdb.Del(ctx, key).Err()

	// 预热两个实例到 Redis 的连接，避免把 TCP 建连时间算进 L2 延迟。
	_ = a.rdb.Set(ctx, "demo:41.2:warm", "1", time.Second).Err()
	_ = b.rdb.Get(ctx, "demo:41.2:warm").Err()
	_ = a.rdb.Del(ctx, "demo:41.2:warm").Err()

	// ① A 冷读：L1 miss → L2 miss → DB；B 再读：L2 命中
	t0 := time.Now()
	_, srcA, _ := a.Get(ctx, key)
	cold := time.Since(t0)
	t0 = time.Now()
	_, srcB, _ := b.Get(ctx, key)
	l2 := time.Since(t0)
	fmt.Printf("== ① 两级读路径 ==\nA 冷读：%v，来源 %s\nB 再读：%v，来源 %s\n", cold.Round(10*time.Microsecond), srcA, l2.Round(10*time.Microsecond), srcB)

	// ② L1 命中延迟（1000 次）
	t0 = time.Now()
	for i := 0; i < 1000; i++ {
		_, _, _ = a.Get(ctx, key)
	}
	l1avg := time.Since(t0) / 1000
	fmt.Printf("A 连续读 1000 次：平均 %v（来源 L1）\n", l1avg.Round(time.Nanosecond))

	// ③ 写：DB → 删 L2 → 广播；两个实例的 L1 都被删
	beforeA, beforeB := a.invalidations.Load(), b.invalidations.Load()
	if err := a.Set(ctx, key, "价 89"); err != nil {
		fmt.Println("写失败:", err)
	}
	okA := waitInvalidations(a, beforeA+1, 500*time.Millisecond)
	okB := waitInvalidations(b, beforeB+1, 500*time.Millisecond)
	vA, srcA, _ := a.Get(ctx, key)
	vB, srcB, _ := b.Get(ctx, key)
	fmt.Printf("\n== ② 写后广播失效 ==\nA 收到失效=%v，B 收到失效=%v\nA 再读：%q（%s），B 再读：%q（%s）\n",
		okA, okB, vA, srcA, vB, srcB)

	// ④ 模拟 B 漏掉广播：停掉 B 的订阅，A 改价；B 仍读到旧值，直到 L1 TTL 到期
	b.StopListener()
	time.Sleep(50 * time.Millisecond) // 等取消订阅生效，模拟 B 确实漏掉这条广播
	if err := a.Set(ctx, key, "价 79"); err != nil {
		fmt.Println("写失败:", err)
	}
	time.Sleep(100 * time.Millisecond)
	vB, srcB, _ = b.Get(ctx, key)
	fmt.Printf("\n== ③ 广播丢失 + TTL 兜底 ==\nB 订阅已停，100ms 后 B 读到：%q（%s，旧值）\n", vB, srcB)
	time.Sleep(l1TTL + 100*time.Millisecond)
	t0 = time.Now()
	vB, srcB, _ = b.Get(ctx, key)
	fmt.Printf("等过 L1 TTL（%v）后 B 读到：%q（%s），本次耗时 %v\n", l1TTL, vB, srcB, time.Since(t0).Round(10*time.Microsecond))

	// ④ 50 个并发请求同时读一个全新的 key：singleflight 只放 1 个回源
	db.m["sku:2"] = "价 199"
	_ = a.rdb.Del(ctx, "demo:41.2:sku:2").Err()
	baseLoads := db.gets.Load()
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, _ = a.Get(ctx, "demo:41.2:sku:2")
		}()
	}
	wg.Wait()
	fmt.Printf("\n== ④ 50 并发冷读：实际回源 %d 次（singleflight 应只放 1 个）==\n", db.gets.Load()-baseLoads)

	fmt.Printf("\n统计：A L1=%d L2=%d DB=%d；B L1=%d L2=%d DB=%d；B 收到失效=%d\n",
		a.hits1.Load(), a.hits2.Load(), a.dbLoads.Load(),
		b.hits1.Load(), b.hits2.Load(), b.dbLoads.Load(), b.invalidations.Load())
}
