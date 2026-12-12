// 41.4 生产版：真实 Redis + MySQL 主库 + 延迟 5 秒的副本，把四种脏缓存跑出来。
//
// 为什么要有副本：真实项目里读多写少，读请求基本都打到从库；从库追不上主库时，
// 回填进缓存的就是旧值。这里用 SOURCE_DELAY=5 的延迟副本把这段延迟放大到能看见。
//
// 依赖（钉死版本）：redis-server 8.10.2、MySQL 26.7.0、go-redis v9.7.0、go-sql-driver/mysql v1.9.3
// 场景：-scenario=order|lag|delfail|cas|all
package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/redis/go-redis/v9"
)

const (
	key       = "product:42"
	fillDelay = 10 * time.Millisecond // 回填耗时：反序列化 + 写缓存 + 网络
)

var (
	flagRedis   = flag.String("redis", "127.0.0.1:6393", "Redis 地址")
	flagMaster  = flag.String("master", "root:@tcp(127.0.0.1:33061)/demo41_4", "主库 DSN")
	flagReplica = flag.String("replica", "root:@tcp(127.0.0.1:33062)/demo41_4", "延迟副本 DSN")
	flagOnly    = flag.String("scenario", "all", "order|lag|delfail|cas|all")
)

var t0 time.Time

func el() int64 { return time.Since(t0).Milliseconds() }

func logf(step, f string, a ...any) {
	fmt.Printf("  +%-4d %-22s %s\n", el(), step, fmt.Sprintf(f, a...))
}

// ---------------------------------------------------------------- 存储层

type product struct {
	Price   int64
	Version int64
}

// 缓存里存成 "版本|价格"：读的时候能一眼看出新旧，CAS 的 Lua 也好解析。
func enc(p product) string { return fmt.Sprintf("%d|%d", p.Version, p.Price) }

func dec(s string) (product, error) {
	var p product
	_, err := fmt.Sscanf(s, "%d|%d", &p.Version, &p.Price)
	return p, err
}

type store struct {
	rdb      *redis.Client
	master   *sql.DB
	replica  *sql.DB
	cacheTTL time.Duration
}

func (s *store) reset(ctx context.Context, price, version int64, waitReplica bool) {
	mustExec(s.master, "UPDATE product SET price=?, version=? WHERE id=42", price, version)
	s.rdb.Del(ctx, key)
	if !waitReplica {
		return
	}
	// 延迟副本要 5 秒才应用这条变更；等它追平，否则下一段测的就不是「刚写完」了
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if s.sameOnBoth() {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	fmt.Println("  ⚠ 副本 15 秒内没追平，检查复制状态")
}

func (s *store) sameOnBoth() bool {
	var m, r product
	mustQuery(s.master, &m)
	mustQuery(s.replica, &r)
	return m == r
}

func (s *store) write(ctx context.Context, price, version int64, cost time.Duration) {
	// 一个事务里改一行，再 SLEEP 把「写库耗时」拉长到能观察的量级
	tx, err := s.master.BeginTx(ctx, nil)
	if err != nil {
		panic(err)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE product SET price=?, version=? WHERE id=42", price, version); err != nil {
		panic(err)
	}
	if _, err := tx.ExecContext(ctx, "DO SLEEP(?)", cost.Seconds()); err != nil {
		panic(err)
	}
	if err := tx.Commit(); err != nil {
		panic(err)
	}
}

// readThrough 是生产读路径：查缓存 → miss 回源（reader 决定读主库还是从库）→ 回填。
// cas=true 时回填走 Lua 版本比较，旧版本的回填被拒。
func (s *store) readThrough(ctx context.Context, reader *sql.DB, from string, cas bool) (product, bool) {
	raw, err := s.rdb.Get(ctx, key).Result()
	if err == nil {
		p, _ := dec(raw)
		logf("读: 命中", "cache price=%d ver=%d", p.Price, p.Version)
		return p, true
	}
	if !errors.Is(err, redis.Nil) {
		panic(err)
	}
	p := product{}
	if err := reader.QueryRowContext(ctx,
		"SELECT price, version FROM product WHERE id=42").Scan(&p.Price, &p.Version); err != nil {
		panic(err)
	}
	logf("读: miss→"+from, "db price=%d ver=%d", p.Price, p.Version)

	time.Sleep(fillDelay) // 读到之后不是立刻写回：编码、网络、GC 都要时间
	if cas {
		ok, err := casSet.Run(ctx, s.rdb, []string{key}, p.Version, enc(p), int(s.cacheTTL.Seconds())).Int()
		if err != nil {
			panic(err)
		}
		if ok == 0 {
			logf("读: 回填被拒", "缓存里已有更新的版本，我这条 ver=%d 丢弃", p.Version)
			return p, false
		}
		logf("读: CAS 回填", "cache price=%d ver=%d", p.Price, p.Version)
		return p, false
	}
	s.rdb.Set(ctx, key, enc(p), s.cacheTTL)
	logf("读: 回填", "cache price=%d ver=%d", p.Price, p.Version)
	return p, false
}

// casSet：只有 ARGV[1]（新版本）严格大于缓存里的版本时才写。
var casSet = redis.NewScript(`
local cur = redis.call('GET', KEYS[1])
if cur then
  local v = tonumber(string.match(cur, '^(%d+)|'))
  if v and v >= tonumber(ARGV[1]) then return 0 end
end
redis.call('SET', KEYS[1], ARGV[2], 'EX', ARGV[3])
return 1
`)

// ---------------------------------------------------------------- 公共小工具

func mustExec(db *sql.DB, q string, args ...any) {
	if _, err := db.Exec(q, args...); err != nil {
		panic(err)
	}
}

func mustQuery(db *sql.DB, p *product) {
	if err := db.QueryRow("SELECT price, version FROM product WHERE id=42").Scan(&p.Price, &p.Version); err != nil {
		panic(err)
	}
}

func (s *store) cacheState(ctx context.Context) (product, bool, time.Duration) {
	raw, err := s.rdb.Get(ctx, key).Result()
	ttl := s.rdb.TTL(ctx, key).Val()
	if errors.Is(err, redis.Nil) {
		return product{}, false, ttl
	}
	p, _ := dec(raw)
	return p, true, ttl
}

func (s *store) verdict(ctx context.Context, title string) {
	var db product
	mustQuery(s.master, &db)
	p, hit, ttl := s.cacheState(ctx)
	if !hit {
		fmt.Printf("%s\n  → 主库 price=%d ver=%d | cache <空>（下次读会回源）| ✓ 一致\n\n",
			title, db.Price, db.Version)
		return
	}
	if p == db {
		fmt.Printf("%s\n  → 主库 price=%d ver=%d | cache price=%d ver=%d | ✓ 一致\n\n",
			title, db.Price, db.Version, p.Price, p.Version)
		return
	}
	fmt.Printf("%s\n  → 主库 price=%d ver=%d | cache price=%d ver=%d | ✗ 脏，TTL 剩 %s\n\n",
		title, db.Price, db.Version, p.Price, p.Version, ttl.Round(time.Second))
}

// ---------------------------------------------------------------- 场景

// ① ② ③：顺序不同，同一组并发时序。读主库，先把「顺序」这件事单独看清。
func (s *store) scenarioOrder(ctx context.Context) {
	fmt.Println("== ①②③ 四种顺序，读请求都在写库过程中到达（读主库）==\n")

	// ① 先删缓存 → 写库
	s.reset(ctx, 89, 2, false)
	s.cacheTTL = 30 * time.Second
	t0 = time.Now()
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.rdb.Del(ctx, key)
		logf("写: 删缓存", "DEL %s", key)
		s.write(ctx, 79, 3, 20*time.Millisecond)
		logf("写: 写库完成", "price=79 ver=3")
	}()
	time.Sleep(5 * time.Millisecond)
	s.readThrough(ctx, s.master, "主库", false)
	<-done
	time.Sleep(fillDelay + 10*time.Millisecond)
	s.verdict(ctx, "① 先删缓存 → 写库")

	// ② 先写库 → 删缓存（读请求先读到旧值，回填晚于删除）
	s.reset(ctx, 89, 2, false)
	t0 = time.Now()
	done = make(chan struct{})
	go func() {
		defer close(done)
		time.Sleep(8 * time.Millisecond) // 等读请求把旧值读走
		s.write(ctx, 79, 3, time.Millisecond)
		logf("写: 写库完成", "price=79 ver=3")
		s.rdb.Del(ctx, key)
		logf("写: 删缓存", "DEL %s", key)
	}()
	time.Sleep(5 * time.Millisecond)
	s.readThrough(ctx, s.master, "主库", false)
	<-done
	time.Sleep(fillDelay + 10*time.Millisecond)
	s.verdict(ctx, "② 先写库 → 删缓存")

	// ③ 延迟双删：第二次删除落到「晚到的回填」之后
	s.reset(ctx, 89, 2, false)
	t0 = time.Now()
	done = make(chan struct{})
	go func() {
		defer close(done)
		time.Sleep(8 * time.Millisecond)
		s.write(ctx, 79, 3, time.Millisecond)
		logf("写: 写库完成", "price=79 ver=3")
		s.rdb.Del(ctx, key)
		logf("写: 第一次删", "DEL %s", key)
		time.Sleep(40 * time.Millisecond)
		s.rdb.Del(ctx, key)
		logf("写: 第二次删", "DEL %s", key)
	}()
	time.Sleep(5 * time.Millisecond)
	s.readThrough(ctx, s.master, "主库", false)
	<-done
	time.Sleep(fillDelay + 10*time.Millisecond)
	s.verdict(ctx, "③ 写库 → 删 → 延迟 40ms 再删")
}

// lag：读请求打到延迟 5 秒的副本上，写完之后立刻读，回填进来的必然是旧值。
func (s *store) scenarioLag(ctx context.Context) {
	fmt.Println("== ④ 主从延迟：写主库 → 读副本 → 回填旧值，旧值一直活到 TTL ==\n")
	s.reset(ctx, 89, 2, true)
	s.cacheTTL = 6 * time.Second // 把这节的 TTL 调小，才能在演示里看到「旧值到期」
	t0 = time.Now()

	s.write(ctx, 79, 3, time.Millisecond)
	logf("写: 主库已提交", "price=79 ver=3")

	s.readThrough(ctx, s.replica, "从库", false) // 副本还在 5 秒延迟里
	s.verdict(ctx, "④-a 写完之后立刻读（从库）")

	_, _, ttl := s.cacheState(ctx)
	fmt.Printf("   缓存里这条旧值还能活 %s；主库已经是 79 了，用户在这段时间里看到的都是 89\n\n",
		ttl.Round(100*time.Millisecond))

	time.Sleep(s.cacheTTL + 300*time.Millisecond) // 等 TTL 到期
	p, hit, _ := s.cacheState(ctx)
	fmt.Printf("   TTL 到期后 cache 还在吗：exists=%v（%v）\n", hit, p)
	s.readThrough(ctx, s.replica, "从库", false) // 副本已追平，这次回填的是新值
	s.verdict(ctx, "④-b TTL 到期后重读")
}

// delfail：删除缓存这一步失败。真实故障是 Redis 挂了、网络断了、或者只删了本地没删 Redis。
func (s *store) scenarioDelFail(ctx context.Context) {
	fmt.Println("== ⑤ 删缓存失败：写库成功、删缓存失败，脏值一直活到 TTL ==\n")
	s.reset(ctx, 89, 2, false)
	s.cacheTTL = 30 * time.Second
	t0 = time.Now()

	// 先把缓存填上（正常读一次）
	s.readThrough(ctx, s.master, "主库", false)
	fmt.Println()

	// 写库成功
	s.write(ctx, 79, 3, time.Millisecond)
	logf("写: 主库已提交", "price=79 ver=3")

	// 删缓存：连到一个没人监听的端口，得到真实的 connection refused
	dead := redis.NewClient(&redis.Options{Addr: "127.0.0.1:6399", DialTimeout: 200 * time.Millisecond})
	defer dead.Close()
	var lastErr error
	for i := 1; i <= 3; i++ {
		lastErr = dead.Del(ctx, key).Err()
		logf(fmt.Sprintf("写: 第 %d 次删缓存", i), "err=%v", lastErr)
		time.Sleep(time.Duration(i) * 50 * time.Millisecond)
	}
	fmt.Printf("  ⚠ 告警：缓存删除连续失败 3 次，key=%s 已进重试队列（进程一重启，队列就没了）\n", key)
	fmt.Printf("   最后一次错误：%v\n\n", lastErr)

	s.verdict(ctx, "⑤ 写库成功 + 删缓存失败")

	_, _, ttl := s.cacheState(ctx)
	fmt.Printf("   脏值的寿命 = TTL = %s。不设 TTL 的缓存，这一条会活到下一次写。\n\n",
		ttl.Round(time.Second))
}

// cas：两个读者先后回填，慢的那个拿的是旧值；比版本号才能拦住它。
func (s *store) scenarioCAS(ctx context.Context) {
	fmt.Println("== ⑥ 版本号 CAS 回填：慢读的旧值不再覆盖新值 ==\n")
	for _, useCAS := range []bool{false, true} {
		name := "裸 SET（不比较版本）"
		if useCAS {
			name = "Lua 比版本后 SET"
		}
		fmt.Printf("-- %s --\n", name)
		s.reset(ctx, 89, 2, false)
		s.cacheTTL = 30 * time.Second
		t0 = time.Now()

		// 慢读：0ms 读到旧值，回填要花 60ms
		slowDone := make(chan struct{})
		go func() {
			defer close(slowDone)
			var p product
			mustQuery(s.master, &p) // 慢查询：先把旧值读走，回填却拖到 60ms 之后
			logf("慢读: 读到", "db price=%d ver=%d", p.Price, p.Version)
			time.Sleep(60 * time.Millisecond)
			if useCAS {
				ok, _ := casSet.Run(ctx, s.rdb, []string{key}, p.Version, enc(p), int(s.cacheTTL.Seconds())).Int()
				if ok == 1 {
					logf("慢读: CAS 回填", "cache price=%d ver=%d", p.Price, p.Version)
				} else {
					logf("慢读: 回填被拒", "缓存已是更新版本，ver=%d 丢弃", p.Version)
				}
			} else {
				s.rdb.Set(ctx, key, enc(p), s.cacheTTL)
				logf("慢读: 回填", "cache price=%d ver=%d", p.Price, p.Version)
			}
		}()

		// 写请求在 10ms 后完成：写库 + 写缓存（带版本）
		time.Sleep(10 * time.Millisecond)
		s.write(ctx, 79, 3, time.Millisecond)
		logf("写: 写库完成", "price=79 ver=3")
		s.rdb.Set(ctx, key, enc(product{Price: 79, Version: 3}), s.cacheTTL)
		logf("写: 更新缓存", "cache price=79 ver=3")

		<-slowDone
		s.verdict(ctx, "  结果")
	}
}

func main() {
	flag.Parse()
	ctx := context.Background()

	rdb := redis.NewClient(&redis.Options{Addr: *flagRedis, DialTimeout: time.Second})
	if err := rdb.Ping(ctx).Err(); err != nil {
		fmt.Printf("Redis 连不上：%v\n", err)
		os.Exit(1)
	}
	master, err := sql.Open("mysql", *flagMaster)
	if err != nil {
		panic(err)
	}
	replica, err := sql.Open("mysql", *flagReplica)
	if err != nil {
		panic(err)
	}
	for _, db := range []*sql.DB{master, replica} {
		db.SetMaxOpenConns(4)
		if err := db.Ping(); err != nil {
			fmt.Printf("MySQL 连不上：%v\n", err)
			os.Exit(1)
		}
	}
	s := &store{rdb: rdb, master: master, replica: replica}

	switch *flagOnly {
	case "order":
		s.scenarioOrder(ctx)
	case "lag":
		s.scenarioLag(ctx)
	case "delfail":
		s.scenarioDelFail(ctx)
	case "cas":
		s.scenarioCAS(ctx)
	default:
		s.scenarioOrder(ctx)
		s.scenarioLag(ctx)
		s.scenarioDelFail(ctx)
		s.scenarioCAS(ctx)
	}
}
