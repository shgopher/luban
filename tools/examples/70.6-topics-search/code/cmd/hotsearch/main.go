// 生产版 B：Redis 8.10.2 ZSet 热搜榜 + Lua 去重 + 冻结 + 开关退路。
// 运行：REDIS_ADDR=127.0.0.1:16397 go run ./cmd/hotsearch
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/redis/go-redis/v9"
)

var ctx = context.Background()

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

// KEYS[1]=当日热搜 ZSet，KEYS[2]=去重 key，KEYS[3]=词冻结标记；ARGV[1]=词，ARGV[2]=去重窗口秒数
var incrScript = redis.NewScript(`
if redis.call('EXISTS', KEYS[3]) == 1 then
  return 0
end
local ok = redis.call('SET', KEYS[2], '1', 'NX', 'EX', ARGV[2])
if not ok then
  return -1
end
redis.call('ZINCRBY', KEYS[1], 1, ARGV[1])
return 1
`)

func main() {
	rdb := redis.NewClient(&redis.Options{Addr: envOr("REDIS_ADDR", "127.0.0.1:16397")})
	must(rdb.Ping(ctx).Err())
	must(rdb.FlushDB(ctx).Err())

	day := "20261219"
	hotKey := "search:hot:" + day

	// 0. 上一版快照（作为关榜退路）
	must(rdb.ZAdd(ctx, "search:hot:snapshot",
		redis.Z{Score: 300, Member: "双11避坑"},
		redis.Z{Score: 180, Member: "定金"},
		redis.Z{Score: 42, Member: "运费险"},
	).Err())

	// 1. 失败路径 1：每来一次搜索就 ZINCRBY，同一个人刷 500 次就上榜 500 分
	for i := 0; i < 500; i++ {
		must(rdb.ZIncrBy(ctx, hotKey+":naive", 1, "双11避坑").Err())
	}
	s, _ := rdb.ZScore(ctx, hotKey+":naive", "双11避坑").Result()
	fmt.Printf("== 1. 失败路径：不按人去重，同一用户搜 500 次 ==\n  naive 榜单「双11避坑」分数 = %.0f\n", s)

	// 2. 修正版：Lua 原子「按 (日期, 词, 用户) 去重，再去重成功才 +1」
	n := 0
	for i := 0; i < 500; i++ {
		r, err := incrScript.Run(ctx, rdb, []string{hotKey, fmt.Sprintf("search:dedupe:%s:双11避坑:u1001", day), "search:hot:freeze:双11避坑"}, "双11避坑", 86400).Int()
		must(err)
		if r == 1 {
			n++
		}
	}
	s, _ = rdb.ZScore(ctx, hotKey, "双11避坑").Result()
	fmt.Printf("== 2. Lua 去重：同一用户 500 次只计 %d 次，当前分数 = %.0f ==\n", n, s)

	// 3. 正常用户：40 个不同用户搜「双11避坑」，20 个搜「定金」，5 个搜「运费险」
	for u := 1; u <= 40; u++ {
		_, err := incrScript.Run(ctx, rdb, []string{hotKey, fmt.Sprintf("search:dedupe:%s:双11避坑:u%04d", day, u), "search:hot:freeze:双11避坑"}, "双11避坑", 86400).Int()
		must(err)
	}
	for u := 1; u <= 20; u++ {
		_, err := incrScript.Run(ctx, rdb, []string{hotKey, fmt.Sprintf("search:dedupe:%s:定金:u%04d", day, u), "search:hot:freeze:定金"}, "定金", 86400).Int()
		must(err)
	}
	for u := 1; u <= 5; u++ {
		_, err := incrScript.Run(ctx, rdb, []string{hotKey, fmt.Sprintf("search:dedupe:%s:运费险:u%04d", day, u), "search:hot:freeze:运费险"}, "运费险", 86400).Int()
		must(err)
	}
	fmt.Println("== 3. 热搜 Top-3（ZREVRANGE）==")
	for i, z := range mustZ(rdb.ZRevRangeWithScores(ctx, hotKey, 0, 2).Result()) {
		fmt.Printf("  #%d %s %.0f\n", i+1, z.Member, z.Score)
	}

	// 4. 失败路径 2：某个词被刷到可疑 → 冻结（Lua 检查冻结 key，冻结后不再加分）
	must(rdb.Set(ctx, "search:hot:freeze:双11避坑", "1", 0).Err())
	r, err := incrScript.Run(ctx, rdb, []string{hotKey, "search:dedupe:20261219:双11避坑:u9999", "search:hot:freeze:双11避坑"}, "双11避坑", 86400).Int()
	must(err)
	s, _ = rdb.ZScore(ctx, hotKey, "双11避坑").Result()
	fmt.Printf("== 4. 失败路径修正：冻结「双11避坑」后新用户再搜 ==\n  Lua 返回=%d（0 表示被冻结拦截），分数仍为 %.0f ==\n", r, s)

	// 5. 可退：关掉热搜开关 → 读上一版快照
	must(rdb.Set(ctx, "search:hot:enabled", "0", 0).Err())
	enabled, _ := rdb.Get(ctx, "search:hot:enabled").Result()
	fmt.Printf("== 5. 可退：search:hot:enabled=%s → 读上一版快照 ==\n", enabled)
	for i, z := range mustZ(rdb.ZRevRangeWithScores(ctx, "search:hot:snapshot", 0, 2).Result()) {
		fmt.Printf("  #%d %s %.0f\n", i+1, z.Member, z.Score)
	}
	_ = rdb.Set(ctx, "search:hot:enabled", "1", 0).Err()
}

func mustZ(zs []redis.Z, err error) []redis.Z {
	must(err)
	return zs
}