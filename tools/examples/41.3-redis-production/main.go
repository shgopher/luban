// 41.3 生产版：Redis 挡住三种故障，MySQL 才是被保护的对象。
//
// 四个场景：
//   ① 穿透：空值缓存 + 参数校验，把「查不到」的重复请求压下去
//   ② 击穿：进程内 singleflight、跨进程 Redis 锁，各能合并多少并发
//   ③ 雪崩：写入时给 TTL 加抖动，用 Redis 里真实的 TTL 分布验证
//   ④ 降级：Redis 连不上时 fail-open + 回源限流（需要先把 Redis 停掉）
//
// 依赖：redis-server 8.x、MySQL 8.x+/26.x、go-redis v9、go-sql-driver/mysql。
package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"math"
	mrand "math/rand"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"
)

const nullMark = "\x00" // 空值占位：正常商品名里不会出现这个字节

var (
	flagRedis = flag.String("redis", "127.0.0.1:6393", "Redis 地址")
	flagMySQL = flag.String("mysql", "root:@tcp(127.0.0.1:33061)/demo41_3", "MySQL DSN")
	flagOnly  = flag.String("only", "1,2,3,4", "只跑哪几个场景，逗号分隔")
)

// ---------------------------------------------------------------- 两层存储

type Product struct {
	ID    int64
	Name  string
	Price int
}

type Store struct {
	db      *sql.DB
	rdb     *redis.Client
	sf      singleflight.Group
	dbCalls int64 // 真正打到 MySQL 的查询次数
}

func NewStore(db *sql.DB, rdb *redis.Client) *Store {
	return &Store{db: db, rdb: rdb}
}

func (s *Store) dbCall()     { atomic.AddInt64(&s.dbCalls, 1) }
func (s *Store) calls() int64 { return atomic.LoadInt64(&s.dbCalls) }
func (s *Store) reset()      { atomic.StoreInt64(&s.dbCalls, 0) }

// queryDB 是唯一碰 MySQL 的地方。SLEEP(0.02) 把单次查询拉到 20ms：
// 并发 ≈ QPS × 耗时，20ms 才能让 200 个并发同时在飞；去掉它单次约 0.3ms，结论不变。
func (s *Store) queryDB(ctx context.Context, id int64) (Product, bool, error) {
	s.dbCall()
	var p Product
	var slept float64
	err := s.db.QueryRowContext(ctx,
		"SELECT id, name, price, SLEEP(0.02) FROM product WHERE id = ?", id).
		Scan(&p.ID, &p.Name, &p.Price, &slept)
	if errors.Is(err, sql.ErrNoRows) {
		return Product{}, false, nil
	}
	if err != nil {
		return Product{}, false, err
	}
	return p, true, nil
}

func cacheKey(id int64) string { return fmt.Sprintf("product:%d", id) }

func decode(id int64, raw string) Product {
	var p Product
	p.ID = id
	fmt.Sscanf(raw, "%s %d", &p.Name, &p.Price)
	return p
}

// ---------------------------------------------------------------- ① 穿透

// GetProduct 是生产读路径：参数校验 → 缓存 → singleflight → DB → 回填。
// useCache=false 时退化成「没有缓存」的对照组。
func (s *Store) GetProduct(ctx context.Context, id int64, useCache bool) (Product, bool, error) {
	if id <= 0 { // 参数校验：非法 ID 不进缓存、不进 DB
		return Product{}, false, nil
	}
	if !useCache {
		return s.queryDB(ctx, id)
	}

	key := cacheKey(id)
	raw, err := s.rdb.Get(ctx, key).Result()
	switch {
	case err == nil && raw == nullMark:
		return Product{}, false, nil // 命中的是空值占位：库里确实没有
	case err == nil:
		return decode(id, raw), true, nil
	case errors.Is(err, redis.Nil):
		// 缓存里没有，往下走
	default:
		// Redis 出错：放行回源，这就是 fail-open
		return s.queryDB(ctx, id)
	}

	// 同一个进程里，200 个并发只让一个去回源，其余共享结果
	v, err, _ := s.sf.Do(key, func() (any, error) {
		return s.loadAndFill(ctx, id)
	})
	if err != nil {
		return Product{}, false, err
	}
	r := v.(result)
	return r.p, r.found, nil
}

type result struct {
	p     Product
	found bool
}

func (s *Store) loadAndFill(ctx context.Context, id int64) (result, error) {
	key := cacheKey(id)
	p, found, err := s.queryDB(ctx, id)
	if err != nil {
		return result{}, err
	}
	if !found {
		// 空值缓存：TTL 60s，远短于正常值；创建成功后写路径会主动 DEL 掉它
		s.rdb.Set(ctx, key, nullMark, 60*time.Second)
		return result{found: false}, nil
	}
	s.rdb.Set(ctx, key, fmt.Sprintf("%s %d", p.Name, p.Price), jitterTTL(300*time.Second))
	return result{p: p, found: true}, nil
}

// jitterTTL 是雪崩的主修法：名义 TTL 不变，实际值在 ±10% 内随机。
func jitterTTL(base time.Duration) time.Duration {
	return time.Duration(float64(base) * (1 + 0.1*(2*mrand.Float64()-1)))
}

func scenarioPenetration(ctx context.Context, s *Store) {
	const ids, hits = 100, 100 // 100 个不存在的 ID，各请求 100 次
	fmt.Println("== ① 穿透：100 个不存在的 ID × 100 次 = 1 万次请求 ==")

	s.reset()
	for i := 0; i < ids; i++ {
		for j := 0; j < hits; j++ {
			s.GetProduct(ctx, int64(900000+i), false)
		}
	}
	fmt.Printf("   无缓存（对照组）：DB %d 次\n", s.calls())

	s.rdb.FlushDB(ctx)
	s.reset()
	for i := 0; i < ids; i++ {
		for j := 0; j < hits; j++ {
			s.GetProduct(ctx, int64(900000+i), true)
		}
	}
	fmt.Printf("   空值缓存 + 参数校验：DB %d 次（100 个 ID 各回源一次）\n", s.calls())

	s.reset()
	for i := 0; i < 1000; i++ {
		s.GetProduct(ctx, int64(-1-i), true) // 负数 ID：连 Redis 都不会碰
	}
	fmt.Printf("   非法 ID（负数）1000 次：DB %d 次\n", s.calls())

	s.reset()
	_, f1, _ := s.GetProduct(ctx, 42, true)
	_, f2, _ := s.GetProduct(ctx, 42, true)
	fmt.Printf("   id=42 连读两次：命中 %v、%v，DB %d 次（第二次走缓存）\n", f1, f2, s.calls())

	// 失败路径：数据后来创建了，但空值键没人删 —— 用户一直看到「不存在」
	const id = 900001
	_, before, _ := s.GetProduct(ctx, id, true) // 先查一次，写入空值占位
	s.db.ExecContext(ctx, "INSERT INTO product (id,name,price) VALUES (?,?,?) "+
		"ON DUPLICATE KEY UPDATE name = VALUES(name)", id, "新品", 199)
	_, stale, _ := s.GetProduct(ctx, id, true)
	s.rdb.Del(ctx, cacheKey(id)) // 写路径该做的事
	_, after, _ := s.GetProduct(ctx, id, true)
	fmt.Printf("   创建后忘删空值键：创建前%v → 创建并写入 DB 后%v → DEL 之后%v\n", before, stale, after)
}

// ---------------------------------------------------------------- ② 击穿

func scenarioBreakdown(ctx context.Context, s *Store) {
	const concurrency = 200
	fmt.Println("\n== ② 击穿：一个热 key 刚过期，200 个并发同时到达 ==")

	s.reset()
	runConcurrent(concurrency, func() { s.queryDB(ctx, 42) })
	fmt.Printf("   无缓存：DB %d 次\n", s.calls())

	// 一个进程内 singleflight
	s.rdb.Del(ctx, cacheKey(42))
	s.reset()
	runConcurrent(concurrency, func() { s.GetProduct(ctx, 42, true) })
	fmt.Printf("   单进程 singleflight：DB %d 次\n", s.calls())

	// 3 个实例各自 singleflight：进程内的合并管不到别人
	s.rdb.Del(ctx, cacheKey(42))
	s.reset()
	runInstances(ctx, s, 3, func(st *Store) { st.GetProduct(ctx, 42, true) })
	fmt.Printf("   3 个实例、各自 singleflight（无锁）：DB %d 次\n", s.calls())

	// 3 个实例 + Redis 锁
	s.rdb.Del(ctx, cacheKey(42))
	s.reset()
	runInstances(ctx, s, 3, func(st *Store) { st.GetWithLock(ctx, 42) })
	fmt.Printf("   3 个实例 + Redis 锁：DB %d 次\n", s.calls())

	// 锁的持有者挂了：PX 租约到期后别人能接手
	lockKey := "lock:rebuild:" + cacheKey(42)
	tokA := newToken()
	okA, _ := s.rdb.SetNX(ctx, lockKey, tokA, 300*time.Millisecond).Result()
	time.Sleep(350 * time.Millisecond) // 持锁进程崩溃，等租约自己过期
	okB, _ := s.rdb.SetNX(ctx, lockKey, newToken(), 300*time.Millisecond).Result()
	fmt.Printf("   持锁者崩溃：A 抢到=%v，A 不释放；350ms 后 B 抢到=%v（PX 租约兜底）\n", okA, okB)
	s.rdb.Del(ctx, lockKey)
}

// runInstances 起 n 个「实例」，每个实例自带独立 singleflight，共享同一个 Redis。
func runInstances(ctx context.Context, s *Store, n int, f func(*Store)) {
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			st := NewStore(s.db, s.rdb)
			var inner sync.WaitGroup
			for j := 0; j < 60; j++ {
				inner.Add(1)
				go func() { defer inner.Done(); f(st) }()
			}
			inner.Wait()
			atomic.AddInt64(&s.dbCalls, st.calls())
		}()
	}
	wg.Wait()
}

// GetWithLock 用 Redis 锁把「跨进程」的并发合并成 1 次回源：
// 抢到锁的人查 DB 并回填，没抢到的人等着重读缓存。
// 锁只负责减少重复回源；正确性仍由「缓存里已经有值」保证。
func (s *Store) GetWithLock(ctx context.Context, id int64) (Product, bool, error) {
	key := cacheKey(id)
	if raw, err := s.rdb.Get(ctx, key).Result(); err == nil {
		if raw == nullMark {
			return Product{}, false, nil
		}
		return decode(id, raw), true, nil
	}

	lockKey := "lock:rebuild:" + key
	tok := newToken()
	ok, err := s.rdb.SetNX(ctx, lockKey, tok, 3*time.Second).Result()
	if err != nil {
		return Product{}, false, err
	}
	if !ok {
		// 没抢到锁：等一会儿再读缓存；最多等 200ms，超时就自己读 DB（宁可重复，也不阻塞用户）
		for i := 0; i < 10; i++ {
			time.Sleep(20 * time.Millisecond)
			if raw, err := s.rdb.Get(ctx, key).Result(); err == nil {
				if raw == nullMark {
					return Product{}, false, nil
				}
				return decode(id, raw), true, nil
			}
		}
		return s.queryDB(ctx, id)
	}
	defer releaseLock(ctx, s.rdb, lockKey, tok) // 只删自己的锁
	r, err := s.loadAndFill(ctx, id)
	return r.p, r.found, err
}

// releaseLock 用 Lua 把「读 + 比对 + 删」做成一个原子动作，
// 否则锁过期后被别人抢到，你会把别人的锁删掉。
func releaseLock(ctx context.Context, rdb *redis.Client, key, tok string) {
	const script = `if redis.call('get',KEYS[1]) == ARGV[1] then return redis.call('del',KEYS[1]) else return 0 end`
	rdb.Eval(ctx, script, []string{key}, tok)
}

func newToken() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func runConcurrent(n int, f func()) {
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); f() }()
	}
	wg.Wait()
}

// ---------------------------------------------------------------- ③ 雪崩

func scenarioAvalanche(ctx context.Context, s *Store) {
	const keys = 300
	fmt.Println("\n== ③ 雪崩：300 个 key 同时预热，TTL 名义值都是 300s ==")

	pipe := s.rdb.Pipeline()
	for i := 0; i < keys; i++ {
		pipe.Set(ctx, fmt.Sprintf("warm:flat:%d", i), "x", 300*time.Second) // 不抖动
		pipe.Set(ctx, fmt.Sprintf("warm:jit:%d", i), "x", jitterTTL(300*time.Second))
	}
	if _, err := pipe.Exec(ctx); err != nil {
		fmt.Println("   预热失败：", err)
		return
	}

	for _, prefix := range []string{"warm:flat:", "warm:jit:"} {
		minTTL, maxTTL, buckets := ttlSpread(ctx, s.rdb, prefix+"*")
		fmt.Printf("   %-5s TTL 区间 %ds–%ds，摊在 %d 个 10 秒桶里，最忙一桶 %d 个\n",
			strings.TrimSuffix(prefix, ":"), minTTL, maxTTL, len(buckets), maxBucket(buckets))
	}
}

func ttlSpread(ctx context.Context, rdb *redis.Client, pattern string) (int, int, map[int]int) {
	buckets := map[int]int{}
	minTTL, maxTTL := math.MaxInt32, -1
	iter := rdb.Scan(ctx, 0, pattern, 200).Iterator()
	for iter.Next(ctx) {
		ttl, err := rdb.TTL(ctx, iter.Val()).Result()
		if err != nil {
			continue
		}
		sec := int(ttl / time.Second)
		if sec < minTTL {
			minTTL = sec
		}
		if sec > maxTTL {
			maxTTL = sec
		}
		buckets[sec/10]++ // 10 秒一个桶：看「同一时刻有多少个 key 一起失效」
	}
	if maxTTL < 0 {
		maxTTL = 0
	}
	return minTTL, maxTTL, buckets
}

func maxBucket(m map[int]int) int {
	max := 0
	for _, v := range m {
		if v > max {
			max = v
		}
	}
	return max
}

// ---------------------------------------------------------------- ④ 降级

// bucket 是一个最小令牌桶：每秒补 rate 个令牌，最多攒 burst 个。
type bucket struct {
	mu     sync.Mutex
	tokens float64
	last   time.Time
	rate   float64
	burst  float64
}

func newBucket(rate, burst float64) *bucket {
	return &bucket{tokens: burst, last: time.Now(), rate: rate, burst: burst}
}

func (b *bucket) Allow() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := time.Now()
	b.tokens = math.Min(b.burst, b.tokens+now.Sub(b.last).Seconds()*b.rate)
	b.last = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

func scenarioDegrade(ctx context.Context, s *Store) {
	const total, concurrency = 1000, 100
	fmt.Println("\n== ④ 降级：Redis 连不上，fail-open + 回源限流 ==")

	err := s.rdb.Ping(ctx).Err() // 这一段要求先把 redis-server 停掉
	fmt.Printf("   Redis Ping：%v\n", err)
	if err == nil {
		fmt.Println("   （Redis 还活着；这一段要停掉 Redis 后单独跑：-only=4）")
		return
	}

	lim := newBucket(500, 500) // 放行 500 QPS，允许攒 500 个瞬时突发
	var ok, rejected int64
	var wg sync.WaitGroup
	s.reset()
	start := time.Now()
	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < total/concurrency; j++ {
				if !lim.Allow() { // 超了直接快速失败，不排队、不回源
					atomic.AddInt64(&rejected, 1)
					continue
				}
				atomic.AddInt64(&ok, 1)
				s.queryDB(ctx, 42)
			}
		}()
	}
	wg.Wait()
	fmt.Printf("   %d 次请求 / %d 并发：放行 %d，拒绝 %d，DB %d 次，耗时 %v\n",
		total, concurrency, ok, rejected, s.calls(), time.Since(start).Round(time.Millisecond))
}

// ---------------------------------------------------------------- 建表与入口

func prepare(ctx context.Context, db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS product (
			id BIGINT PRIMARY KEY,
			name VARCHAR(64) NOT NULL,
			price INT NOT NULL
		)`,
		`INSERT INTO product (id, name, price) VALUES (42, '机械键盘', 399)
		 ON DUPLICATE KEY UPDATE name = VALUES(name), price = VALUES(price)`,
	}
	for _, q := range stmts {
		if _, err := db.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	return nil
}

func main() {
	flag.Parse()
	ctx := context.Background()

	db, err := sql.Open("mysql", *flagMySQL)
	if err != nil {
		fmt.Println("MySQL 连接失败：", err)
		os.Exit(1)
	}
	defer db.Close()
	db.SetMaxOpenConns(50) // 连接池上限：新手最容易忽略的就是这个数
	if err := prepare(ctx, db); err != nil {
		fmt.Println("建表失败：", err)
		os.Exit(1)
	}

	rdb := redis.NewClient(&redis.Options{
		Addr:         *flagRedis,
		DialTimeout:  50 * time.Millisecond,
		ReadTimeout:  100 * time.Millisecond,
		WriteTimeout: 100 * time.Millisecond,
		MaxRetries:   1,
		PoolSize:     50,
	})
	defer rdb.Close()

	s := NewStore(db, rdb)
	for _, one := range strings.Split(*flagOnly, ",") {
		switch strings.TrimSpace(one) {
		case "1":
			scenarioPenetration(ctx, s)
		case "2":
			scenarioBreakdown(ctx, s)
		case "3":
			scenarioAvalanche(ctx, s)
		case "4":
			scenarioDegrade(ctx, s)
		}
	}
}
