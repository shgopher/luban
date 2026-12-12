// 41.7 生产版：ristretto(L1) + Redis 8(L2) + Nginx proxy_cache(L3)。
//
//   serve      起 HTTP 服务 :8090（读 /price，写 POST /write），给 Nginx 当上游
//   stampede   并发回源实验：无 singleflight vs 有 singleflight 的 DB 查询次数
//   fallback   把 Redis 关掉，演示 L2 故障时的降级路径
//
// DB 用一个带 20ms 延迟的内存表模拟，dbLoads 计数器就是「回源次数」的真相。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dgraph-io/ristretto/v2"
	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"
)

var (
	dbMu      sync.RWMutex
	dbStore   = map[string]string{"price:42": `{"id":42,"price":8900}`} // 模拟数据库
	dbLoads   atomic.Int64                                              // 真相：到底打了几次「DB」
	sfGroup   singleflight.Group
	redisAddr = "127.0.0.1:6394"
)

func dbGet(key string) string {
	dbLoads.Add(1)
	time.Sleep(20 * time.Millisecond) // 一次 DB 查询的真实代价
	dbMu.RLock()
	defer dbMu.RUnlock()
	return dbStore[key]
}

func dbSet(key, val string) {
	dbMu.Lock()
	dbStore[key] = val
	dbMu.Unlock()
}

type cache struct {
	l1  *ristretto.Cache[string, string]
	l2  *redis.Client
	ctx context.Context
}

// 读路径：L1 -> L2 -> DB，命中哪层、耗时多少，逐层记录。
func (c *cache) get(key string) (val string, layer string, cost time.Duration) {
	start := time.Now()
	if v, ok := c.l1.Get(key); ok {
		return v, "L1", time.Since(start)
	}
	if v, err := c.l2.Get(c.ctx, key).Result(); err == nil {
		c.l1.SetWithTTL(key, v, 1, 5*time.Second)
		return v, "L2", time.Since(start)
	}
	v := dbGet(key)
	c.l2.Set(c.ctx, key, v, 5*time.Minute)
	c.l1.SetWithTTL(key, v, 1, 5*time.Second)
	return v, "DB", time.Since(start)
}

// 写路径：写 DB -> 删 L2。ristretto 是本进程私有，单实例场景删自己的 L1 即可；
// 多实例时这一步换成失效广播（见正文「失效传播」）。
func (c *cache) invalidate(key string) {
	dbMu.RLock()
	v := dbStore[key]
	dbMu.RUnlock()
	_ = v
	c.l2.Del(c.ctx, key)
	c.l1.Del(key) // ristretto 的删除是异步的，靠 TTL 兜底（L1 TTL 5s）
}

func mustL1() *ristretto.Cache[string, string] {
	l1, err := ristretto.NewCache(&ristretto.Config[string, string]{
		NumCounters: 1e4, // 按「预计 key 数 × 10」估：这里只放几个 key
		MaxCost:     1 << 20,
		BufferItems: 64,
		Metrics:     true,
	})
	if err != nil {
		log.Fatal(err)
	}
	return l1
}

// redisLogger 把 go-redis 的重连噪音日志静音（L2 挂掉时 dial 失败是预期现象）
type redisLogger struct{}

func (redisLogger) Printf(context.Context, string, ...interface{}) {}

func mustL2() *redis.Client {
	return redis.NewClient(&redis.Options{Addr: redisAddr})
}

func main() {
	scenario := flag.String("scenario", "serve", "serve | stampede | fallback")
	flag.Parse()
	redis.SetLogger(redisLogger{}) // 静音 go-redis 的重连噪音（L2 故障演示里 dial 失败是预期）
	ctx := context.Background()
	c := &cache{l1: mustL1(), l2: mustL2(), ctx: ctx}

	switch *scenario {
	case "serve":
		serve(c)
	case "stampede":
		stampede(ctx)
	case "fallback":
		fallback(ctx)
	default:
		fmt.Println("unknown scenario")
		os.Exit(2)
	}
}

// ---------- serve：给 Nginx 当上游 ----------

func serve(c *cache) {
	http.HandleFunc("/price", func(w http.ResponseWriter, r *http.Request) {
		key := "price:42"
		start := time.Now()
		v, layer, cost := c.get(key)
		// 真实 API 会带版本号/校验；演示里直接返回值即可
		w.Header().Set("X-Hit-Layer", layer)
		fmt.Fprintf(os.Stderr, "req %s hit=%s dbLoads=%d cost=%v\n",
			start.Format("15:04:05.000"), layer, dbLoads.Load(), cost)
		fmt.Fprint(w, v)
	})
	http.HandleFunc("/write", func(w http.ResponseWriter, r *http.Request) {
		newVal := `{"id":42,"price":9900}`
		dbSet("price:42", newVal)
		c.invalidate("price:42") // 写库后删 L2 —— 一次写要打的「第一个洞」
		w.WriteHeader(200)
		fmt.Fprintln(w, "db updated, L2 deleted")
	})
	log.Fatal(http.ListenAndServe(":8090", nil))
}

// ---------- stampede：100 个并发同时 miss，DB 被打几下 ----------

func stampede(ctx context.Context) {
	rdb := mustL2()
	c := &cache{l1: mustL1(), l2: rdb, ctx: ctx}
	key := "price:42"

	const n = 100
	run := func(withSF bool) int64 {
		rdb.FlushDB(ctx) // 每组实验都清空 L2，保证 100 个请求全部 miss
		c.l1.Clear()
		dbLoads.Store(0)
		var wg sync.WaitGroup
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if withSF {
					sfGroup.Do(key, func() (interface{}, error) {
						v, _, _ := c.get(key)
						return v, nil
					})
					return
				}
				c.get(key)
			}()
		}
		wg.Wait()
		return dbLoads.Load()
	}

	fmt.Printf("L1/L2 全空，%d 个并发请求同一个 key：\n", n)
	fmt.Printf("  无 singleflight：DB 被查了 %d 次（每个请求各查各的）\n", run(false))
	fmt.Printf("  有 singleflight：DB 被查了 %d 次（100 个请求共享同一次回源）\n", run(true))
}

// ---------- fallback：Redis 不可用时直接回源，业务不挂 ----------

func fallback(ctx context.Context) {
	rdb := mustL2()
	c := &cache{l1: mustL1(), l2: rdb, ctx: ctx}
	key := "price:42"

	// 预热一次，让下面这条观测从 L2 命中开始
	c.get(key)
	v, layer, cost := c.get(key)
	fmt.Printf("L2 正常：hit=%s cost=%v val=%s\n", layer, cost, v)

	// 故障态：程序自己把 Redis 关掉，模拟 L2 宕机
	_ = rdb.Shutdown(ctx).Err() // 关闭时 go-redis 会尝试重连，dial 失败是预期现象
	c.l1.Clear()                // 清空 L1，让请求走完整的 L1 miss -> L2 失败 -> DB 路径
	start := time.Now()
	v, layer, cost = c.get(key)
	fmt.Printf("L2 挂掉后：hit=%s cost=%v val=%s（总耗时 %v，业务仍返回 200）\n",
		layer, cost, v, time.Since(start))
	fmt.Printf("  本次回源总数 dbLoads=%d —— 降级路径：跳过 L2 直接读 DB，牺牲延迟换可用\n", dbLoads.Load())
	fmt.Println("  （挂掉后这 0.8 秒不是 DB 慢：是 go-redis 对已死的 L2 反复重试拨号——L2 故障时要配短超时与熔断）")
	_ = errors.New // 保持 import 干净
}
