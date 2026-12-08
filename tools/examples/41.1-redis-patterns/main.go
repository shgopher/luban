// 41.1 缓存模式的生产版：用真实 Redis（go-redis v9）演示旁路、读穿、写穿、写回。
//
// 与 41.1-cache-patterns 的区别：那一版用 sleep 模拟缓存与数据库，讲“一次写经过谁”；
// 这一版把缓存换成真实 Redis，讲“生产里怎么连、怎么设 TTL、怎么处理缓存失败、
// 怎么用 Redis Stream 做写回缓冲”。
//
// 跑之前先起一个本地 Redis（不要用生产实例）：
//
//	redis-server --port 6391 --save "" --appendonly no
//	go run .
//
// 数据库仍用进程内 map + 20ms 延迟模拟；把 db.go 换成 *sql.DB 的 Set/Get 即可。
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"
)

const (
	keyTTL     = 30 * time.Second // 业务 key 的兜底过期时间
	nullTTL    = 5 * time.Second  // 空值标记的过期时间，防止长期把“不存在”钉死
	opTimeout  = 200 * time.Millisecond
	dbLatency  = 20 * time.Millisecond
	demoPrefix = "demo:41.1:"
	streamKey  = demoPrefix + "write:order"
	groupName  = "db-flusher"
)

var errNotFound = errors.New("not found")

// ---------- 模拟数据库：生产里换成 *sql.DB ----------

type DB struct {
	mu   sync.Mutex
	m    map[string]string
	gets atomic.Int64
	sets atomic.Int64
}

func newDB() *DB { return &DB{m: map[string]string{}} }

func (d *DB) Get(ctx context.Context, k string) (string, bool, error) {
	if err := sleep(ctx, dbLatency); err != nil {
		return "", false, err
	}
	d.gets.Add(1)
	d.mu.Lock()
	defer d.mu.Unlock()
	v, ok := d.m[k]
	return v, ok, nil
}

func (d *DB) Set(ctx context.Context, k, v string) error {
	if err := sleep(ctx, dbLatency); err != nil {
		return err
	}
	d.sets.Add(1)
	d.mu.Lock()
	defer d.mu.Unlock()
	d.m[k] = v
	return nil
}

// SetMany 是写回刷盘用的批量 upsert：一批 50 条也只付一次 DB 延迟。
func (d *DB) SetMany(ctx context.Context, kvs map[string]string) error {
	if len(kvs) == 0 {
		return nil
	}
	if err := sleep(ctx, dbLatency); err != nil {
		return err
	}
	d.sets.Add(int64(len(kvs)))
	d.mu.Lock()
	defer d.mu.Unlock()
	for k, v := range kvs {
		d.m[k] = v
	}
	return nil
}

func (d *DB) stats() (gets, sets int64) { return d.gets.Load(), d.sets.Load() }

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// ---------- 生产版 Redis 客户端 ----------

func newRedis(addr string) *redis.Client {
	return redis.NewClient(&redis.Options{
		Addr:         addr,
		PoolSize:     20, // 按并发度和 Redis 连接上限估，不要拍脑袋开到 500
		MinIdleConns: 2,  // 避免流量突增时集中建连
		DialTimeout:  100 * time.Millisecond,
		ReadTimeout:  50 * time.Millisecond, // 缓存慢不能拖死业务，超时就走库
		WriteTimeout: 50 * time.Millisecond,
		MaxRetries:   2,
	})
}

func opCtx(parent context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(parent, opTimeout)
}

// ---------- ① 旁路 Cache-Aside ----------

type AsideRepo struct {
	rdb   *redis.Client
	db    *DB
	group singleflight.Group
}

func (r *AsideRepo) Get(ctx context.Context, k string) (string, error) {
	cctx, cancel := opCtx(ctx)
	defer cancel()

	v, err := r.rdb.Get(cctx, k).Result()
	switch {
	case err == nil:
		return v, nil
	case errors.Is(err, redis.Nil):
		// 未命中，走下面的回源
	default:
		// Redis 故障：生产里要记录并告警，然后降级读库，而不是把错误抛给用户
		fmt.Printf("  [warn] redis get %s: %v（降级读库）\n", k, err)
	}

	// singleflight：同一个 key 的并发 miss 只放一个请求去查库
	vv, err, _ := r.group.Do(k, func() (any, error) {
		// 用不带取消的 ctx，避免第一个调用方超时把同组其它请求一起拖失败
		base := context.WithoutCancel(ctx)
		bctx, bcancel := context.WithTimeout(base, 2*time.Second)
		defer bcancel()

		v, ok, err := r.db.Get(bctx, k)
		if err != nil {
			return "", err
		}
		if !ok {
			return "", errNotFound
		}
		if err := r.rdb.Set(bctx, k, v, keyTTL).Err(); err != nil {
			fmt.Printf("  [warn] 回填 %s 失败: %v（不影响本次读）\n", k, err)
		}
		return v, nil
	})
	if err != nil {
		return "", err
	}
	return vv.(string), nil
}

func (r *AsideRepo) Write(ctx context.Context, k, v string) error {
	cctx, cancel := opCtx(ctx)
	defer cancel()

	if err := r.db.Set(cctx, k, v); err != nil {
		return err
	}
	// 删除而不是更新；删除失败返回错误，由上层重试或记录，TTL 兜底
	if err := r.rdb.Del(cctx, k).Err(); err != nil {
		return fmt.Errorf("写库成功、删缓存失败: %w", err)
	}
	return nil
}

// ---------- ② 读穿 Read-Through ----------

// Loader 由使用方注册；Redis 本身没有 loader，读穿发生在客户端封装层。
type Loader func(ctx context.Context, k string) (string, bool, error)

type ReadThrough struct {
	rdb    *redis.Client
	load   Loader
	group  singleflight.Group
	null   string
	dbHits atomic.Int64 // 仅用于演示：loader 真正查库的次数
}

func (c *ReadThrough) GetOrLoad(ctx context.Context, k string) (string, error) {
	cctx, cancel := opCtx(ctx)
	defer cancel()

	v, err := c.rdb.Get(cctx, k).Result()
	if err == nil {
		if v == c.null {
			return "", errNotFound
		}
		return v, nil
	}
	if !errors.Is(err, redis.Nil) {
		fmt.Printf("  [warn] redis get %s: %v（降级走 loader）\n", k, err)
	}

	vv, err, _ := c.group.Do(k, func() (any, error) {
		base := context.WithoutCancel(ctx)
		bctx, bcancel := context.WithTimeout(base, 2*time.Second)
		defer bcancel()

		c.dbHits.Add(1)
		v, ok, err := c.load(bctx, k)
		if err != nil {
			return "", err
		}
		if !ok {
			// 空值缓存：防止不存在的 key 每次都打库（穿透）
			_ = c.rdb.Set(bctx, k, c.null, nullTTL).Err()
			return "", errNotFound
		}
		if err := c.rdb.Set(bctx, k, v, keyTTL).Err(); err != nil {
			fmt.Printf("  [warn] 回填 %s 失败: %v（不影响本次读）\n", k, err)
		}
		return v, nil
	})
	if err != nil {
		return "", err
	}
	return vv.(string), nil
}

// ---------- ③ 写穿 Write-Through ----------

type WriteThrough struct {
	rdb *redis.Client
	db  *DB
}

func (s *WriteThrough) Write(ctx context.Context, k, v string) error {
	cctx, cancel := opCtx(ctx)
	defer cancel()

	if err := s.db.Set(cctx, k, v); err != nil {
		return err
	}
	if err := s.rdb.Set(cctx, k, v, keyTTL).Err(); err != nil {
		// 库已新、缓存旧：先尝试删缓存，再返回错误让上层重试/告警；TTL 兜底
		_ = s.rdb.Del(context.WithoutCancel(ctx), k).Err()
		return fmt.Errorf("写库成功、写缓存失败: %w", err)
	}
	return nil
}

// ---------- ④ 写回 Write-Behind：Redis Stream 做持久缓冲 ----------

type WriteBehind struct {
	rdb *redis.Client
	db  *DB
}

func (s *WriteBehind) Write(ctx context.Context, k, v string) error {
	cctx, cancel := opCtx(ctx)
	defer cancel()
	// 不要用 MAXLEN 直接裁剪：它会把最老的、可能还没 ACK 的消息一起删掉。
	// 生产里按“已 ACK 的 ID 水位”做 XTRIM MINID，或至少监控 stream 长度与 PEL。
	return s.rdb.XAdd(cctx, &redis.XAddArgs{
		Stream: streamKey,
		Values: map[string]any{"key": k, "val": v},
	}).Err()
}

func (s *WriteBehind) EnsureGroup(ctx context.Context) error {
	err := s.rdb.XGroupCreateMkStream(ctx, streamKey, groupName, "0").Err()
	if err != nil && !strings.Contains(err.Error(), "BUSYGROUP") {
		return err
	}
	return nil
}

// FlushOnce 读一批新消息，批量写库，成功后再 XACK。
// 顺序很重要：先写库再 ACK；写库失败就不 ACK，消息留在 PEL 里等重试。
func (s *WriteBehind) FlushOnce(ctx context.Context, consumer string, count int64) (int, error) {
	res, err := s.rdb.XReadGroup(ctx, &redis.XReadGroupArgs{
		Group:    groupName,
		Consumer: consumer,
		Streams:  []string{streamKey, ">"},
		Count:    count,
		Block:    100 * time.Millisecond,
	}).Result()
	if errors.Is(err, redis.Nil) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}

	kvs := make(map[string]string, len(res[0].Messages))
	ids := make([]string, 0, len(res[0].Messages))
	for _, m := range res[0].Messages {
		kvs[m.Values["key"].(string)] = m.Values["val"].(string)
		ids = append(ids, m.ID)
	}
	if err := s.db.SetMany(ctx, kvs); err != nil {
		return 0, err // 不 ACK，消息留在 PEL，重启后还能捞回来
	}
	if err := s.rdb.XAck(ctx, streamKey, groupName, ids...).Err(); err != nil {
		return 0, err
	}
	return len(ids), nil
}

// RecoverPending 在“消费者崩溃后重启”时读自己的 PEL（ID 为 "0"），把没 ACK 的写补上。
func (s *WriteBehind) RecoverPending(ctx context.Context, consumer string, count int64) (int, error) {
	res, err := s.rdb.XReadGroup(ctx, &redis.XReadGroupArgs{
		Group:    groupName,
		Consumer: consumer,
		Streams:  []string{streamKey, "0"},
		Count:    count,
		Block:    -1, // 不阻塞；PEL 为空时立即返回
	}).Result()
	if errors.Is(err, redis.Nil) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}

	kvs := make(map[string]string, len(res[0].Messages))
	ids := make([]string, 0, len(res[0].Messages))
	for _, m := range res[0].Messages {
		kvs[m.Values["key"].(string)] = m.Values["val"].(string)
		ids = append(ids, m.ID)
	}
	if err := s.db.SetMany(ctx, kvs); err != nil {
		return 0, err
	}
	if err := s.rdb.XAck(ctx, streamKey, groupName, ids...).Err(); err != nil {
		return 0, err
	}
	return len(ids), nil
}

// 仅演示“进程在写库前崩了”：只领取消息，不写库也不 ACK。
func (s *WriteBehind) ClaimWithoutAck(ctx context.Context, consumer string, count int64) (int, error) {
	res, err := s.rdb.XReadGroup(ctx, &redis.XReadGroupArgs{
		Group:    groupName,
		Consumer: consumer,
		Streams:  []string{streamKey, ">"},
		Count:    count,
		Block:    -1, // 演示用：没有新消息就立即返回
	}).Result()
	if errors.Is(err, redis.Nil) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return len(res[0].Messages), nil
}

// ---------- 工具 ----------

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func clearDemo(ctx context.Context, rdb *redis.Client) error {
	iter := rdb.Scan(ctx, 0, demoPrefix+"*", 100).Iterator()
	for iter.Next(ctx) {
		if err := rdb.Del(ctx, iter.Val()).Err(); err != nil {
			return err
		}
	}
	return iter.Err()
}

func main() {
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "127.0.0.1:6391"
	}
	rdb := newRedis(addr)
	defer rdb.Close()

	ctx := context.Background()
	if err := rdb.Ping(ctx).Err(); err != nil {
		fmt.Printf("连不上 Redis %s：%v\n先执行 redis-server --port 6391 --save \"\" --appendonly no\n", addr, err)
		os.Exit(1)
	}
	must(clearDemo(ctx, rdb))
	fmt.Printf("Redis 已连接：%s\n", addr)

	// ① 旁路
	aside := &AsideRepo{rdb: rdb, db: newDB()}
	must(aside.Write(ctx, demoPrefix+"sku:1", "价 99"))
	exists, _ := rdb.Exists(ctx, demoPrefix+"sku:1").Result()
	fmt.Printf("\n== ① 旁路：写库后删缓存 ==\n写后 EXISTS=%d（应 0，说明是删除而不是更新）\n", exists)

	t0 := time.Now()
	v, err := aside.Get(ctx, demoPrefix+"sku:1")
	miss := time.Since(t0)
	must(err)
	ttl, _ := rdb.TTL(ctx, demoPrefix+"sku:1").Result()
	t0 = time.Now()
	_, _ = aside.Get(ctx, demoPrefix+"sku:1")
	hit := time.Since(t0)
	fmt.Printf("读 miss=%v → %q，回填后 TTL=%v；再读 hit=%v\n", miss.Round(10*time.Microsecond), v, ttl.Round(time.Second), hit.Round(10*time.Microsecond))

	// 并发 miss：20 个请求同时读同一个冷 key，singleflight 只放 1 个查库
	cold := demoPrefix + "sku:cold"
	before, _ := aside.db.stats()
	var wg sync.WaitGroup
	start := time.Now()
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = aside.Get(ctx, cold)
		}()
	}
	wg.Wait()
	after, _ := aside.db.stats()
	fmt.Printf("20 并发读冷 key：耗时 %v，查库次数 %d（singleflight 合并后应为 1）\n",
		time.Since(start).Round(time.Millisecond), after-before)

	// ② 读穿
	rt := &ReadThrough{rdb: rdb, null: "\x00nil", load: func(c context.Context, k string) (string, bool, error) {
		return aside.db.Get(c, k)
	}}
	missing := demoPrefix + "sku:missing"
	for i := 0; i < 2; i++ {
		_, err := rt.GetOrLoad(ctx, missing)
		if !errors.Is(err, errNotFound) {
			fmt.Printf("  期望 not found，实际 %v\n", err)
		}
	}
	rtTTL, _ := rdb.TTL(ctx, missing).Result()
	fmt.Printf("\n== ② 读穿：客户端封装 loader + 空值缓存 ==\n不存在的 key 读两次：loader 查库 %d 次（应 1），空值标记 TTL=%v\n", rt.dbHits.Load(), rtTTL.Round(time.Second))

	// ③ 写穿
	wt := &WriteThrough{rdb: rdb, db: newDB()}
	must(wt.Write(ctx, demoPrefix+"order:1", "已支付"))
	// 模拟“写库成功、写缓存失败”：DB 照写，缓存用已取消的 ctx 写
	must(wt.db.Set(ctx, demoPrefix+"order:1", "已发货"))
	badCtx, cancel := context.WithCancel(ctx)
	cancel()
	cacheErr := rdb.Set(badCtx, demoPrefix+"order:1", "已发货", keyTTL).Err()
	old, _ := rdb.Get(ctx, demoPrefix+"order:1").Result()
	dbv, _, _ := wt.db.Get(ctx, demoPrefix+"order:1")
	fmt.Printf("\n== ③ 写穿：库与缓存同步写 ==\n写缓存失败：%v\n此时 DB=%q、缓存=%q（读到旧值），TTL 兜底=%v\n",
		cacheErr, dbv, old, keyTTL)

	// ④ 写回：Redis Stream 缓冲
	wb := &WriteBehind{rdb: rdb, db: newDB()}
	must(wb.EnsureGroup(ctx))
	const batch = 50
	for i := 0; i < batch; i++ {
		must(wb.Write(ctx, fmt.Sprintf("%smetric:%03d", demoPrefix, i), fmt.Sprint(i)))
	}
	_, before = wb.db.stats()
	n, err := wb.FlushOnce(ctx, "flusher-1", 1000)
	must(err)
	_, after = wb.db.stats()
	pending, _ := rdb.XPending(ctx, streamKey, groupName).Result()
	fmt.Printf("\n== ④ 写回：Redis Stream + 批量刷库 ==\n写入 %d 条后刷盘 %d 条：DB 写次数 +%d（批量 1 次），PEL 未 ACK=%d\n",
		batch, n, after-before, pending.Count)

	// 崩溃恢复：领取 10 条后“进程崩了”，不写库、不 ACK；重启后从 PEL 捞回
	const crashN = 10
	startID := demoPrefix + "crash:"
	for i := 0; i < crashN; i++ {
		must(wb.Write(ctx, fmt.Sprintf("%s%02d", startID, i), "v"))
	}
	claimed, err := wb.ClaimWithoutAck(ctx, "flusher-2", 100)
	must(err)
	pending, _ = rdb.XPending(ctx, streamKey, groupName).Result()
	_, dbBefore := wb.db.stats()
	recovered, err := wb.RecoverPending(ctx, "flusher-2", 100)
	must(err)
	_, dbAfter := wb.db.stats()
	pendingAfter, _ := rdb.XPending(ctx, streamKey, groupName).Result()
	fmt.Printf("崩溃：领取 %d 条未 ACK，PEL=%d；重启后从 PEL 刷回 %d 条，DB 写 %d 条，PEL=%d\n",
		claimed, pending.Count, recovered, dbAfter-dbBefore, pendingAfter.Count)
}
