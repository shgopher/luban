// 41.5 生产版：对着真实 Redis 把「淘汰」和「TTL」两件事各跑一遍。
//
// 八段实验，全部是真实命令 + 真实输出，没有任何模拟：
//
//	① maxmemory 8MB + allkeys-lru：写满之后淘汰真的在发生（evicted_keys 增长）
//	② noeviction：写满之后第一条真实报错
//	③ volatile-lru 但所有 key 都没设 TTL：退化成 noeviction，一条都不淘汰、直接报错
//	④ 同一个「热 key + 7 万冷 key 洪泛」场景，allkeys-lru 把热 key 冲掉、allkeys-lfu 保住
//	⑤ OBJECT FREQ：LFU 的频次计数长什么样（新 key 初值 5，热 key 12）
//	⑥ 过期字典开销：12 万条 key 加 TTL 前后 used_memory 差多少
//	⑦ 5000 个 key 同一时刻过期 vs 加抖动：每 100ms 采样 expired_keys，看峰值差多少
//	⑧ 主从：主库关掉主动过期后，过期 key 留在主库内存里；从库不主动删、读返回空
//
// 跑之前（两个实例，端口别和别的实验撞）：
//
//	redis-server --port 6411 --save "" --appendonly no --enable-debug-command yes
//	redis-server --port 6412 --replicaof 127.0.0.1 6411 --save "" --appendonly no
//
// 然后：
//
//	go run .
//
// ⚠️ 程序会 FLUSHALL 并改 maxmemory / maxmemory-policy，只对上面这种一次性实例跑。
package main

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

var (
	masterAddr  = env("REDIS_MASTER", "127.0.0.1:6411")
	replicaAddr = env("REDIS_REPLICA", "127.0.0.1:6412")
)

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

const (
	maxMem     = "8mb"
	valSize    = 100
	chunk      = 1000
	sampleTick = 100 * time.Millisecond
)

func main() {
	ctx := context.Background()
	m := redis.NewClient(&redis.Options{Addr: masterAddr})
	defer m.Close()

	ver, _ := m.Do(ctx, "INFO", "server").Text()
	fmt.Printf("== 环境：Redis %s · 主库 %s · 从库 %s ==\n\n",
		field(ver, "redis_version"), masterAddr, replicaAddr)

	must(m.FlushAll(ctx).Err(), "flushall")
	must(cfg(m, ctx, "maxmemory", "0"), "maxmemory 0")

	sec1Eviction(ctx, m)
	sec2NoEviction(ctx, m)
	sec3VolatileNoTTL(ctx, m)
	sec4HotKey(ctx, m)
	sec5ObjectFreq(ctx, m)
	sec6ExpireDict(ctx, m)
	sec7Avalanche(ctx, m)
	sec8Replica(ctx, m)

	// 收尾：把实例恢复成「不限内存 + 默认策略 + 清空」
	must(cfg(m, ctx, "maxmemory", "0"), "reset maxmemory")
	must(cfg(m, ctx, "maxmemory-policy", "noeviction"), "reset policy")
	must(m.FlushAll(ctx).Err(), "flushall")
	fmt.Println("\n== 收尾：maxmemory=0、policy=noeviction、数据已清空 ==")
}

// ---------- ① 淘汰真的在发生 ----------

func sec1Eviction(ctx context.Context, m *redis.Client) {
	fmt.Println("== ① maxmemory 8MB + allkeys-lru：写满之后淘汰真的在发生 ==")
	must(m.FlushAll(ctx).Err(), "flushall")
	must(cfg(m, ctx, "maxmemory", maxMem), "set maxmemory")
	must(cfg(m, ctx, "maxmemory-policy", "allkeys-lru"), "set policy")

	base := statInt(ctx, m, "evicted_keys")
	t0 := time.Now()
	n, err := fill(ctx, m, "e:", 0, 120000, valSize)
	el := time.Since(t0)

	fmt.Printf("写入 %d 个 key（value %d 字节）用时 %s，写入过程报错：%v\n", n, valSize, el.Round(time.Millisecond), err)
	fmt.Printf("DBSIZE（还留着多少）      = %d\n", mustInt(m.DBSize(ctx)))
	fmt.Printf("evicted_keys 增量        = %d（写入前 %d）\n", statInt(ctx, m, "evicted_keys")-base, base)
	fmt.Printf("used_memory / maxmemory  = %s / %s\n",
		memHuman(ctx, m, "used_memory_human"), memHuman(ctx, m, "maxmemory_human"))
	fmt.Println("读数：内存顶在 8MB 不再涨，多出来的 key 被逐个淘汰——这就是 maxmemory-policy 在干活。")
	fmt.Println()
}

// ---------- ② noeviction：写满就报错 ----------

func sec2NoEviction(ctx context.Context, m *redis.Client) {
	fmt.Println("== ② 换成 noeviction：写满之后第一条真实报错 ==")
	must(m.FlushAll(ctx).Err(), "flushall")
	must(cfg(m, ctx, "maxmemory", maxMem), "set maxmemory")
	must(cfg(m, ctx, "maxmemory-policy", "noeviction"), "set policy")

	base := statInt(ctx, m, "evicted_keys")
	done, errStr := fillUntilOOM(ctx, m, "n:", 0, 300000, valSize)
	size := mustInt(m.DBSize(ctx))
	fmt.Printf("写到这个份上被拒：DBSIZE=%d（最后一批 1000 条里只有 %d 条落库），evicted_keys 增量=%d\n",
		size, size-done, statInt(ctx, m, "evicted_keys")-base)
	fmt.Printf("Redis 返回的原始错误：%s\n", errStr)
	fmt.Println("读数：noeviction 一个都不淘汰，代价是写操作直接失败——缓存实例配它等于把故障面从「命中率下降」换成「写报错」。")
	fmt.Println()
}

// ---------- ③ volatile-lru 但没有 key 设 TTL ----------

func sec3VolatileNoTTL(ctx context.Context, m *redis.Client) {
	fmt.Println("== ③ volatile-lru + 所有 key 都没设 TTL：退化成 noeviction ==")
	must(m.FlushAll(ctx).Err(), "flushall")
	must(cfg(m, ctx, "maxmemory", maxMem), "set maxmemory")
	must(cfg(m, ctx, "maxmemory-policy", "volatile-lru"), "set policy")

	base := statInt(ctx, m, "evicted_keys")
	done, errStr := fillUntilOOM(ctx, m, "v:", 0, 300000, valSize)
	size := mustInt(m.DBSize(ctx))
	fmt.Printf("写到这个份上被拒：DBSIZE=%d（最后一批 1000 条里只有 %d 条落库），evicted_keys 增量=%d（一个都没淘汰）\n",
		size, size-done, statInt(ctx, m, "evicted_keys")-base)
	fmt.Printf("Redis 返回的原始错误：%s\n", errStr)
	fmt.Println("读数：volatile-* 只在「设了 TTL 的 key」里挑人淘汰；一个都没设 TTL 时它无人可挑，行为退化成 noeviction。")
	fmt.Println()
}

// ---------- ④ 热 key：LRU 被冲掉、LFU 保住 ----------

func sec4HotKey(ctx context.Context, m *redis.Client) {
	fmt.Println("== ④ 同一个场景跑两遍：热 key 读 200 次后，被 7 万个冷 key 洪泛 ==")
	must(cfg(m, ctx, "maxmemory", maxMem), "set maxmemory")

	for _, policy := range []string{"allkeys-lru", "allkeys-lfu"} {
		must(m.FlushAll(ctx).Err(), "flushall")
		must(cfg(m, ctx, "maxmemory-policy", policy), "set policy")

		// 先铺 3 万个冷 key，再放一个热 key 并读 200 次
		fill(ctx, m, "cold:", 0, 30000, valSize)
		must(m.Set(ctx, "hot:sku42", strings.Repeat("v", valSize), 0).Err(), "set hot")
		for i := 0; i < 200; i++ {
			must(m.Get(ctx, "hot:sku42").Err(), "get hot")
		}
		// 停 1.5 秒：Redis 记录「多久没被访问」的时钟精度是秒级，
		// 不停这一下，热 key 和接下来写入的冷 key 在时钟上看起来一样新，LRU 就分不出先后。
		time.Sleep(1500 * time.Millisecond)
		before := mustInt(m.Exists(ctx, "hot:sku42"))

		// 洪泛：再来 7 万个冷 key（相当于一次全表扫描 / 批量导入）
		base := statInt(ctx, m, "evicted_keys")
		fill(ctx, m, "cold:", 30000, 100000, valSize)
		after := mustInt(m.Exists(ctx, "hot:sku42"))

		fmt.Printf("%-12s 洪泛前热 key 存在=%d → 洪泛后存在=%d；期间淘汰 %d 个，DBSIZE=%d\n",
			policy, before, after, statInt(ctx, m, "evicted_keys")-base, mustInt(m.DBSize(ctx)))
	}
	fmt.Println("读数：LRU 只看「最近有没有被访问」，一次批量写入就能把热 key 挤出去；")
	fmt.Println("      LFU 看「历史被访问过多少次」，热 key 的计数高于新来的冷 key，所以活下来。")
	fmt.Println("      这正是「一次全表扫描冲掉热数据」这个 LRU 缺点的真实样子。")
	fmt.Println()
}

// ---------- ⑤ OBJECT FREQ ----------

func sec5ObjectFreq(ctx context.Context, m *redis.Client) {
	fmt.Println("== ⑤ OBJECT FREQ：allkeys-lfu 下频次计数长什么样 ==")
	must(m.FlushAll(ctx).Err(), "flushall")
	must(cfg(m, ctx, "maxmemory", maxMem), "set maxmemory")
	must(cfg(m, ctx, "maxmemory-policy", "allkeys-lfu"), "set policy")

	fill(ctx, m, "cold:", 0, 1000, valSize)
	must(m.Set(ctx, "hot:sku42", strings.Repeat("v", valSize), 0).Err(), "set hot")
	fresh, _ := m.Do(ctx, "OBJECT", "FREQ", "cold:1").Int64()
	for i := 0; i < 200; i++ {
		must(m.Get(ctx, "hot:sku42").Err(), "get hot")
	}
	hot, _ := m.Do(ctx, "OBJECT", "FREQ", "hot:sku42").Int64()
	lf, _ := m.ConfigGet(ctx, "lfu-log-factor").Result()
	decay, _ := m.ConfigGet(ctx, "lfu-decay-time").Result()

	fmt.Printf("刚写入、没被读过的新 key  freq = %d\n", fresh)
	fmt.Printf("被 GET 200 次的热 key      freq = %d\n", hot)
	fmt.Printf("lfu-log-factor = %v，lfu-decay-time = %v（分钟）\n", lf["lfu-log-factor"], decay["lfu-decay-time"])
	fmt.Println("读数：① 计数是对数增长，不是 200——Redis 用「次数越多涨得越慢」把 8 位计数器用满；")
	fmt.Println("      ② 新 key 一落地就有 5 分（不是 0），这是 Redis 内置的「新 key 保护」，");
	fmt.Println("         免得刚写进来的 key 立刻被淘汰——纯 LFU 模拟器里没有这一条。")
	fmt.Println()
}

// ---------- ⑥ 过期字典开销 ----------

func sec6ExpireDict(ctx context.Context, m *redis.Client) {
	fmt.Println("== ⑥ 过期字典开销：12 万条 key 加 TTL 前后 used_memory 差多少 ==")
	must(m.FlushAll(ctx).Err(), "flushall")
	must(cfg(m, ctx, "maxmemory", "0"), "set maxmemory 0")

	const n = 120000
	fill(ctx, m, "t:", 0, n, valSize)
	m0 := memInt(ctx, m, "used_memory")
	for i := 0; i < n; i += chunk {
		pipe := m.Pipeline()
		for j := i; j < i+chunk && j < n; j++ {
			pipe.Expire(ctx, fmt.Sprintf("t:%d", j), time.Hour)
		}
		if _, err := pipe.Exec(ctx); err != nil {
			panic(err)
		}
	}
	m1 := memInt(ctx, m, "used_memory")
	fmt.Printf("加 TTL 前 used_memory = %d 字节，加完 = %d 字节\n", m0, m1)
	fmt.Printf("差值 %d 字节 / %d 条 = 约 %d 字节/条\n", m1-m0, n, (m1-m0)/n)
	fmt.Println("读数：TTL 不是免费的——每条 TTL 在过期字典里占一个条目（dictEntry + 哈希槽位摊销）。")
	fmt.Println("      1 亿条就是几个 GB 的纯开销，只为记住「谁什么时候该走」。")
	fmt.Println()
}

// ---------- ⑦ 同一时刻过期 vs 抖动 ----------

func sec7Avalanche(ctx context.Context, m *redis.Client) {
	fmt.Println("== ⑦ 5000 个 key 同一时刻过期 vs 加抖动：每 100ms 采样 expired_keys ==")
	must(m.FlushAll(ctx).Err(), "flushall")
	must(cfg(m, ctx, "maxmemory", "0"), "set maxmemory 0")

	run := func(name string, ttl func(i int) time.Duration) {
		must(m.FlushAll(ctx).Err(), "flushall")
		pipe := m.Pipeline()
		for i := 0; i < 5000; i++ {
			pipe.Set(ctx, fmt.Sprintf("a:%d", i), "v", ttl(i))
		}
		if _, err := pipe.Exec(ctx); err != nil {
			panic(err)
		}
		base := statInt(ctx, m, "expired_keys")
		var buckets []int
		prev := 0
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			time.Sleep(sampleTick)
			cur := statInt(ctx, m, "expired_keys") - base
			buckets = append(buckets, cur-prev) // 每个 100ms 窗口里新过期的条数
			prev = cur
		}
		max, total := 0, prev
		for _, b := range buckets {
			if b > max {
				max = b
			}
		}
		fmt.Printf("%s：5 秒内累计过期 %d 个，单个 100ms 窗口峰值 %d 个\n", name, total, max)
		fmt.Printf("   每 100ms 新过期条数：%v\n", buckets)
	}
	run("同一时刻过期（全部 PX 2000）", func(int) time.Duration { return 2 * time.Second })
	rnd := rand.New(rand.NewSource(42))
	run("加抖动（PX 2000 + 0~2000ms 随机）", func(int) time.Duration {
		return 2*time.Second + time.Duration(rnd.Intn(2000))*time.Millisecond
	})
	fmt.Println("读数：同一时刻过期时，几千个 key 在同一个 100ms 窗口里一起消失——同一瞬间全部回源，")
	fmt.Println("      这就是雪崩的形状；加抖动后过期被摊到 2 秒里，每个窗口只走一小批。")
	fmt.Println()
}

// ---------- ⑧ 主从与过期 ----------

func sec8Replica(ctx context.Context, m *redis.Client) {
	fmt.Println("== ⑧ 主从：主库关掉主动过期后，过期 key 留在内存里；从库不主动删、读返回空 ==")
	r := redis.NewClient(&redis.Options{Addr: replicaAddr})
	defer r.Close()
	if err := r.Ping(ctx).Err(); err != nil {
		fmt.Printf("跳过：从库 %s 连不上（%v）。按 README 起一个 --replicaof 实例再跑这一段。\n\n", replicaAddr, err)
		return
	}
	// 等复制链路就绪
	up := false
	for i := 0; i < 40 && !up; i++ {
		info, _ := r.Do(ctx, "INFO", "replication").Text()
		up = field(info, "master_link_status") == "up"
		if !up {
			time.Sleep(250 * time.Millisecond)
		}
	}
	if !up {
		fmt.Println("跳过：从库复制链路没起来（master_link_status != up）。")
		fmt.Println()
		return
	}

	must(m.FlushAll(ctx).Err(), "flushall")
	time.Sleep(300 * time.Millisecond)
	// 关掉主库的主动过期，只留惰性删除（读到了才删）
	if err := m.Do(ctx, "DEBUG", "SET-ACTIVE-EXPIRE", "0").Err(); err != nil {
		fmt.Printf("跳过：主库没开 --enable-debug-command yes（%v）。\n\n", err)
		return
	}
	defer m.Do(ctx, "DEBUG", "SET-ACTIVE-EXPIRE", "1")

	must(m.Set(ctx, "demo:ttl", "v", 2*time.Second).Err(), "set ttl key")
	time.Sleep(4 * time.Second) // 早就过点了

	// 注意顺序：先只读 DBSIZE（不碰这个 key）。任何对 key 的读都会触发主库的惰性删除。
	md := mustInt(m.DBSize(ctx))
	rd := mustInt(r.DBSize(ctx))
	fmt.Printf("过点 2 秒后：主库 DBSIZE=%d、从库 DBSIZE=%d（两边内存里都还留着这个 key）\n", md, rd)

	ex, _ := r.Exists(ctx, "demo:ttl").Result()
	gt, _ := r.Get(ctx, "demo:ttl").Result()
	fmt.Printf("从库读它：EXISTS=%d、GET=%q（已过期，读不到值；从库 expired_keys=%d，一个都没自己删）\n",
		ex, gt, statInt(ctx, r, "expired_keys"))

	// 主库读一次 → 惰性删除 → DEL 同步到从库
	mExp0 := statInt(ctx, m, "expired_keys")
	m.Get(ctx, "demo:ttl") // 过期的 key，GET 返回 redis.Nil；这里只关心它触发的删除
	time.Sleep(500 * time.Millisecond)
	fmt.Printf("主库 GET 一次触发惰性删除：主库 expired_keys +%d，主库 DBSIZE=%d，从库 DBSIZE=%d\n",
		statInt(ctx, m, "expired_keys")-mExp0, mustInt(m.DBSize(ctx)), mustInt(r.DBSize(ctx)))
	fmt.Println("读数：过期 ≠ 删除。删除要么等主库的定期扫描，要么等有人读到它；")
	fmt.Println("      从库连这两件事都不做，只等主库的删除命令同步过来——所以「已过期的 key」可以长期占着从库内存。")
	fmt.Println()
}

// ---------- 工具 ----------

// fill 批量写 key，返回成功写完的条数与错误（OOM 时会中断）。
func fill(ctx context.Context, m *redis.Client, prefix string, from, to, size int) (int, error) {
	written := 0
	val := strings.Repeat("v", size)
	for i := from; i < to; i += chunk {
		pipe := m.Pipeline()
		end := i + chunk
		if end > to {
			end = to
		}
		for j := i; j < end; j++ {
			pipe.Set(ctx, prefix+strconv.Itoa(j), val, 0)
		}
		if _, err := pipe.Exec(ctx); err != nil {
			return written, err
		}
		written += end - i
	}
	return written, nil
}

// fillUntilOOM 一直写，直到 Redis 拒绝；返回「整批写完的条数」与原始错误文本。
// 注意：失败的那一批里，前几条可能已经落库（Redis 是一条条执行的），
// 所以「到底停在哪个 key」要用 DBSIZE 读，不要用这里的返回值当边界。
func fillUntilOOM(ctx context.Context, m *redis.Client, prefix string, from, to, size int) (int, string) {
	n, err := fill(ctx, m, prefix, from, to, size)
	if err == nil {
		return n, "（没写满，没触发错误）"
	}
	return n, err.Error()
}

func statInt(ctx context.Context, c *redis.Client, key string) int {
	info, err := c.Do(ctx, "INFO", "stats").Text()
	if err != nil {
		return -1
	}
	v, _ := strconv.Atoi(field(info, key))
	return v
}

func memInt(ctx context.Context, c *redis.Client, key string) int {
	info, err := c.Do(ctx, "INFO", "memory").Text()
	if err != nil {
		return -1
	}
	v, _ := strconv.Atoi(field(info, key))
	return v
}

func memHuman(ctx context.Context, c *redis.Client, key string) string {
	info, _ := c.Do(ctx, "INFO", "memory").Text()
	return field(info, key)
}

func field(info, key string) string {
	for _, line := range strings.Split(info, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if strings.HasPrefix(line, key+":") {
			return strings.TrimSpace(line[len(key)+1:])
		}
	}
	return ""
}

func cfg(c *redis.Client, ctx context.Context, k, v string) error {
	return c.ConfigSet(ctx, k, v).Err()
}

func mustInt(cmd *redis.IntCmd) int {
	v, err := cmd.Result()
	if err != nil && !errors.Is(err, redis.Nil) {
		return -1
	}
	return int(v)
}

func must(err error, what string) {
	if err != nil {
		panic(fmt.Sprintf("%s 失败：%v", what, err))
	}
}
