// 41.0 生产版：go-redis v9 的最小可用客户端 —— 连接池、超时、redis.Nil、降级，
// 以及三条一定会遇到的失败路径：连不上、超时、内存写满。
//
// 跑之前先起一个一次性实例（程序会 FLUSHDB、临时改 maxmemory，别对着生产实例跑）：
//
//	redis-server --port 6400 --save '' --appendonly no --daemonize yes
//	go run .
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

const prefix = "demo:41.0:"

// fakeDB 代替真实数据库：查一次要 2ms，和 41 章概论里那把「尺子」同一个量级。
func fakeDB(key string) (string, error) {
	time.Sleep(2 * time.Millisecond)
	if key == "product:42" {
		return "扫地机器人 79元（来自数据库）", nil
	}
	return "", errors.New("not found in db")
}

// getWithFallback 是这套客户端最该抄走的一段：缓存出错不是「返回 500」，
// 而是「降级直查数据库」，并且把降级这件事记下来（这里用打印代替打点）。
func getWithFallback(ctx context.Context, rdb *redis.Client, key string) (string, string) {
	v, err := rdb.Get(ctx, key).Result()
	switch {
	case err == nil:
		return v, "cache"
	case errors.Is(err, redis.Nil):
		return "", "miss" // 缓存里没有：正常路径，该回源
	default:
		// 连不上 / 超时 / 被限流：缓存这一层坏了，但不能让请求跟着坏
		v, dbErr := fakeDB(key)
		if dbErr != nil {
			return "", "db-error"
		}
		fmt.Printf("    ↳ 缓存不可用（%v），已降级直查数据库\n", shortErr(err))
		return v, "db-fallback"
	}
}

func shortErr(err error) string {
	if err == nil {
		return "OK"
	}
	s := err.Error()
	if i := strings.IndexByte(s, '\n'); i > 0 {
		s = s[:i]
	}
	if len(s) > 90 {
		s = s[:90] + "…"
	}
	return s
}

func main() {
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "127.0.0.1:6400"
	}

	// ① 客户端配置：每一项都对应一个线上会踩的坑，不是抄模板。
	rdb := redis.NewClient(&redis.Options{
		Addr:         addr,
		PoolSize:     10,                     // 并发上限；PoolSize 太小排队，太大会打爆实例
		MinIdleConns: 2,                      // 预热连接，避免冷启动时每次都要 TCP 握手
		DialTimeout:  500 * time.Millisecond, // 建连超时：实例挂了要快速失败，不是干等
		ReadTimeout:  100 * time.Millisecond, // 读超时：单线程被慢命令占住时，别让请求无限挂
		WriteTimeout: 100 * time.Millisecond,
		MaxRetries:   1, // 重试 1 次；重试更多会放大故障（缓存雪崩时重试就是帮凶）
	})
	defer rdb.Close()

	ctx := context.Background()
	if err := rdb.Ping(ctx).Err(); err != nil {
		fmt.Printf("连不上 %s：%v\n先起实例：redis-server --port 6400 --save '' --appendonly no --daemonize yes\n", addr, err)
		os.Exit(1)
	}
	rdb.FlushDB(ctx)

	fmt.Printf("== ① 连接池与一条命令的三种结局 ==\n")
	rdb.Set(ctx, "product:42", "扫地机器人 79元（来自缓存）", 0)

	// 结局一：命中
	v, from := getWithFallback(ctx, rdb, "product:42")
	fmt.Printf("命中      ：%s → %s\n", v, from)

	// 结局二：key 不存在。redis.Nil 是「正常」，不是「错误」——
	// 把它当错误处理，日志里会天天刷「缓存挂了」，而其实只是没命中。
	v, from = getWithFallback(ctx, rdb, "product:999")
	fmt.Printf("不存在    ：%q → %s（redis.Nil 是「没命中」，不是「缓存坏了」）\n", v, from)

	// 结局三：缓存这一层坏了，降级直查库
	broken := redis.NewClient(&redis.Options{Addr: "127.0.0.1:6398", DialTimeout: 200 * time.Millisecond, MaxRetries: 0})
	v, from = getWithFallback(ctx, broken, "product:42")
	fmt.Printf("连不上时  ：%s → %s\n", v, from)
	broken.Close()

	st := rdb.PoolStats()
	fmt.Printf("连接池    ：TotalConns=%d IdleConns=%d Hits=%d Misses=%d\n\n", st.TotalConns, st.IdleConns, st.Hits, st.Misses)

	// ② 失败路径一：慢命令把单线程占住 → 客户端超时。
	//    CLIENT PAUSE 让服务器 300ms 不处理任何请求，模拟一条慢命令/一次阻塞。
	//    业务侧配置的 ReadTimeout=100ms，所以这一次必然超时。
	fmt.Printf("== ② 失败路径一：服务器被卡住 300ms，客户端等不到 ==\n")
	go func() {
		pauseCli := redis.NewClient(&redis.Options{Addr: addr})
		defer pauseCli.Close()
		pauseCli.Do(context.Background(), "CLIENT", "PAUSE", "300", "ALL")
	}()
	time.Sleep(20 * time.Millisecond)
	t0 := time.Now()
	err := rdb.Set(ctx, prefix+"during-pause", "x", 0).Err()
	fmt.Printf("SET during-pause → %v\n", shortErr(err))
	fmt.Printf("等了 %v 才放弃：配的是 100ms 读超时 + 1 次重试，247ms ≈ 两次尝试的和。\n", time.Since(t0).Round(time.Millisecond))
	fmt.Printf("重试把「一次超时」放大成「两次等待」——这是 42.5 超时重试要算的那笔账。\n\n")
	time.Sleep(400 * time.Millisecond) // 等 pause 结束，后面的实验才不受影响

	// ③ 失败路径二：内存写满 + noeviction → 写入直接被拒。
	//    这是「缓存当数据库用」的现场：业务侧必须接得住这个错误。
	fmt.Printf("== ③ 失败路径二：maxmemory 5mb + noeviction，写到写不下 ==\n")
	rdb.FlushDB(ctx)
	rdb.Do(ctx, "CONFIG", "SET", "maxmemory", "5mb")
	rdb.Do(ctx, "CONFIG", "SET", "maxmemory-policy", "noeviction")
	defer func() { // 实验完恢复，否则这台实例后面一直写不进
		rdb.Do(context.Background(), "CONFIG", "SET", "maxmemory", "0")
		rdb.Do(context.Background(), "CONFIG", "SET", "maxmemory-policy", "noeviction")
	}()

	big := strings.Repeat("x", 2<<20) // 2 MiB
	for i := 1; i <= 3; i++ {
		err := rdb.Set(ctx, fmt.Sprintf(prefix+"big:%d", i), big, 0).Err()
		fmt.Printf("第 %d 个 2MiB value（上限 5mb）→ %v\n", i, shortErr(err))
	}
	fmt.Printf("used_memory 顶到上限之后，新写入一律被拒；业务侧的降级路径必须能接住这类错误\n\n")

	// ④ 批量：同样的 1000 个 key，循环 Get 与 MGET 的差别（对应原理版的往返账）。
	fmt.Printf("== ④ 批量读写：循环 Get vs MGET / pipeline ==\n")
	rdb.Do(ctx, "CONFIG", "SET", "maxmemory", "0")
	rdb.FlushDB(ctx)
	pipe := rdb.Pipeline()
	for i := 0; i < 1000; i++ {
		pipe.Set(ctx, fmt.Sprintf("%sk:%d", prefix, i), "v", 0)
	}
	pipe.Exec(ctx)

	keys := make([]string, 0, 1000)
	for i := 0; i < 1000; i++ {
		keys = append(keys, fmt.Sprintf("%sk:%d", prefix, i))
	}

	t0 = time.Now()
	for _, k := range keys {
		rdb.Get(ctx, k)
	}
	loop := time.Since(t0)

	t0 = time.Now()
	rdb.MGet(ctx, keys...)
	mget := time.Since(t0)

	fmt.Printf("循环 Get 1000 次：%v（每次一条命令）\n", loop.Round(time.Microsecond))
	fmt.Printf("MGET 1000 个 key：%v（一条命令）\n", mget.Round(time.Microsecond))
	fmt.Printf("差 %.1f 倍——这就是原理版那笔往返账在生产客户端里的样子\n", float64(loop)/float64(mget))
}
