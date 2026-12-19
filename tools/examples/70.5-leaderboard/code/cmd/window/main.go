// 周期结算与滚动窗口实测：
// 6 个 10 分钟桶 → ZUNIONSTORE 合并成 1 小时榜；滑出最早桶、加入新桶后再滚动一次。
// 同时量 6 桶 × 1 万成员的合并耗时。
// 运行：go run ./cmd/window
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/redis/go-redis/v9"
)

const addr = "127.0.0.1:16395"

func main() {
	ctx := context.Background()
	rdb := redis.NewClient(&redis.Options{Addr: addr, PoolSize: 8})
	defer rdb.Close()
	if err := rdb.Ping(ctx).Err(); err != nil {
		fmt.Println("ERR:", err)
		os.Exit(1)
	}
	buckets := []string{
		"rank:live:20261218:00", "rank:live:20261218:01", "rank:live:20261218:02",
		"rank:live:20261218:03", "rank:live:20261218:04", "rank:live:20261218:05",
	}
	rdb.Del(ctx, append(buckets, "rank:live:20261218:06", "rank:hot:hour:2026121814", "rank:hot:rolling:1h")...)

	// 小样本：便于手算对账。桶 0..5 每个 10 分钟窗口内的加权互动数。
	values := [][3]int{
		{5, 1, 0}, // 桶0: c1=5 c2=1 c3=0 c4=0
		{3, 0, 2}, // 桶1
		{4, 6, 0}, // 桶2
		{0, 0, 7}, // 桶3（下面单独加 c4=1）
		{2, 3, 0}, // 桶4
		{0, 1, 0}, // 桶5（下面单独加 c4=10）
	}
	for b, v := range values {
		key := buckets[b]
		rdb.ZIncrBy(ctx, key, float64(v[0]), "c:000000000001")
		rdb.ZIncrBy(ctx, key, float64(v[1]), "c:000000000002")
		rdb.ZIncrBy(ctx, key, float64(v[2]), "c:000000000003")
	}
	rdb.ZIncrBy(ctx, buckets[3], 1, "c:000000000004")
	rdb.ZIncrBy(ctx, buckets[5], 10, "c:000000000004")
	for _, k := range buckets {
		rdb.Expire(ctx, k, 30*time.Minute)
	}

	// 合并 6 个 10 分钟桶 = 固定小时桶 [14:00, 15:00)
	rdb.ZUnionStore(ctx, "rank:hot:hour:2026121814", &redis.ZStore{Keys: buckets, Aggregate: "SUM"})
	fmt.Println("== 固定小时桶：6 个 10 分钟桶 ZUNIONSTORE 合并（AGGREGATE SUM）==")
	for _, z := range rdb.ZRevRangeWithScores(ctx, "rank:hot:hour:2026121814", 0, -1).Val() {
		fmt.Printf("  %s %.0f\n", z.Member, z.Score)
	}

	// 滚动窗口：时间前进 10 分钟，滑出桶 00，加入桶 06（c3 涨 8）。
	rdb.Del(ctx, "rank:live:20261218:06")
	rdb.ZIncrBy(ctx, "rank:live:20261218:06", 8, "c:000000000003")
	rdb.Expire(ctx, "rank:live:20261218:06", 30*time.Minute)
	roll := append(buckets[1:], "rank:live:20261218:06")
	rdb.ZUnionStore(ctx, "rank:hot:rolling:1h", &redis.ZStore{Keys: roll, Aggregate: "SUM"})
	fmt.Println("== 滚动 1 小时窗口：滑出桶 00、加入桶 06 后重新合并 ==")
	for _, z := range rdb.ZRevRangeWithScores(ctx, "rank:hot:rolling:1h", 0, -1).Val() {
		fmt.Printf("  %s %.0f\n", z.Member, z.Score)
	}
	fmt.Printf("旧桶 00 TTL=%v（过期自动退场，不需要清理任务）\n", rdb.TTL(ctx, buckets[0]).Val().Round(time.Second))

	// 规模：6 个桶各 1 万成员，合并成 1 小时榜的耗时与大小。
	const n = 10000
	bigBuckets := make([]string, 6)
	for b := 0; b < 6; b++ {
		key := fmt.Sprintf("rank:hot:bench:bucket:%d", b)
		bigBuckets[b] = key
		rdb.Del(ctx, key)
		pipe := rdb.Pipeline()
		for i := 0; i < n; i++ {
			pipe.ZAdd(ctx, key, redis.Z{Score: float64((i*37+b*13)%1000 + 1), Member: fmt.Sprintf("c:%012d", i+1)})
		}
		if _, err := pipe.Exec(ctx); err != nil {
			fmt.Println("ERR:", err)
			os.Exit(1)
		}
	}
	rdb.Del(ctx, "rank:hot:bench:merged")
	t0 := time.Now()
	rdb.ZUnionStore(ctx, "rank:hot:bench:merged", &redis.ZStore{Keys: bigBuckets, Aggregate: "SUM"})
	d := time.Since(t0)
	mem, _ := rdb.Do(ctx, "MEMORY", "USAGE", "rank:hot:bench:merged").Int64()
	fmt.Printf("== 规模：6 桶 × %d 成员合并 1 次耗时 %v，合并结果 ZCARD=%d，内存 %.2f MB ==\n",
		n, d, rdb.ZCard(ctx, "rank:hot:bench:merged").Val(), float64(mem)/1024/1024)
	fmt.Printf("24 小时按 10 分钟桶要合并 %d 个桶；常用做法是先合成小时桶，24 小时再合并 24 个桶\n", 144)
}