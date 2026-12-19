// 生产版：Redis 7.4.1 ZSet 排行榜实测。
//
// 覆盖：同分排序、10 万条榜单内存与 TopN 延迟、ZREVRANK 名次查询、
// 单 key 与 16 分片 Top100 归并、原子指针切换（含写错顺序的真实失败输出）、
// 刷榜冻结的 Lua 原子脚本、可退开关。
//
// 前置：Redis 7.4.1 @ 127.0.0.1:16395
// 运行：go run ./cmd/zsetrank
package main

import (
	"context"
	"fmt"
	"math"
	"os"
	"sort"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	addr   = "127.0.0.1:16395"
	nItems = 100000
	shards = 16
)

var (
	ctx = context.Background()
	rdb *redis.Client
)

func must(err error) {
	if err != nil {
		fmt.Println("ERR:", err)
		os.Exit(1)
	}
}

func heat(likes, comments, collects int, ageHours float64) float64 {
	raw := float64(likes) + 3*float64(comments) + 2*float64(collects)
	return raw / math.Pow(ageHours+2, 1.5)
}

type scored struct {
	member string
	score  float64
}

func percentile(ds []time.Duration, p float64) time.Duration {
	cp := append([]time.Duration(nil), ds...)
	sort.Slice(cp, func(i, j int) bool { return cp[i] < cp[j] })
	idx := int(float64(len(cp)-1) * p)
	return cp[idx]
}

func main() {
	rdb = redis.NewClient(&redis.Options{Addr: addr, PoolSize: 16})
	defer rdb.Close()
	pong, err := rdb.Ping(ctx).Result()
	must(err)
	info, err := rdb.Do(ctx, "INFO", "server").Text()
	must(err)
	fmt.Printf("Redis %s @ %s PING=%s\n", field(info, "redis_version"), addr, pong)
	rdb.Del(ctx, "rank:70.5:tie:raw", "rank:70.5:tie:pad")

	// 1. 同分成员顺序：不补零 vs 补零
	fmt.Println("\n== 1. 同分成员排序（score 都是 100）==")
	rdb.ZAdd(ctx, "rank:70.5:tie:raw", redis.Z{Score: 100, Member: "9"}, redis.Z{Score: 100, Member: "10"}, redis.Z{Score: 100, Member: "11"})
	rawOrder := rdb.ZRevRange(ctx, "rank:70.5:tie:raw", 0, -1).Val()
	rdb.ZAdd(ctx, "rank:70.5:tie:pad", redis.Z{Score: 100, Member: "c:000000000009"}, redis.Z{Score: 100, Member: "c:000000000010"}, redis.Z{Score: 100, Member: "c:000000000011"})
	padOrder := rdb.ZRevRange(ctx, "rank:70.5:tie:pad", 0, -1).Val()
	fmt.Printf("未补零 ZREVRANGE: %v（想按数值 11>10>9，实际按字典序）\n", rawOrder)
	fmt.Printf("补零   ZREVRANGE: %v（字符串序 = 数值序）\n", padOrder)

	// 2. 建 10 万条日榜
	fmt.Println("\n== 2. 建 10 万条日榜（ZADD pipeline，每批 1000）==")
	dayKey := "rank:hot:day:20261218"
	rdb.Del(ctx, dayKey)
	type row struct {
		id    string
		score float64
	}
	rows := make([]row, nItems)
	for i := 0; i < nItems; i++ {
		id := fmt.Sprintf("c:%012d", i+1)
		s := heat((i*37)%500, (i*13)%50, (i*7)%80, float64(i%48))
		rows[i] = row{id: id, score: s}
	}
	t0 := time.Now()
	pipe := rdb.Pipeline()
	for i, r := range rows {
		pipe.ZAdd(ctx, dayKey, redis.Z{Score: r.score, Member: r.id})
		if (i+1)%1000 == 0 {
			_, err := pipe.Exec(ctx)
			must(err)
			pipe = rdb.Pipeline()
		}
	}
	if pipe.Len() > 0 {
		_, err := pipe.Exec(ctx)
		must(err)
	}
	buildDur := time.Since(t0)
	card := rdb.ZCard(ctx, dayKey).Val()
	mem, _ := rdb.Do(ctx, "MEMORY", "USAGE", dayKey).Int64()
	fmt.Printf("ZADD %d 条耗时: %v，ZCARD=%d，MEMORY USAGE=%d bytes（%.2f MB）\n", nItems, buildDur, card, mem, float64(mem)/1024/1024)
	top10 := rdb.ZRevRangeWithScores(ctx, dayKey, 0, 9).Val()
	fmt.Println("Top-10：")
	for i, z := range top10 {
		fmt.Printf("  #%2d %s %.2f\n", i+1, z.Member, z.Score)
	}
	rankCmd := rdb.ZRevRank(ctx, dayKey, "c:000000095473")
	fmt.Printf("ZREVRANK c:000000095473 = %d（0-based，第 %d 名），ZSCORE = %.2f\n",
		rankCmd.Val(), rankCmd.Val()+1, rdb.ZScore(ctx, dayKey, "c:000000095473").Val())
	last := rdb.ZRevRank(ctx, dayKey, "c:000000000001")
	fmt.Printf("ZREVRANK c:000000000001 = %d（榜单末尾也查得到，展示时 +1 得第 %d 名）\n", last.Val(), last.Val()+1)
	missing := rdb.ZRevRank(ctx, dayKey, "c:999999999999")
	if missing.Err() == redis.Nil {
		fmt.Println("ZREVRANK c:999999999999 = nil（成员不在榜上，读侧展示「未上榜」）")
	} else {
		must(missing.Err())
		fmt.Printf("ZREVRANK c:999999999999 = %d\n", missing.Val())
	}

	// 3. 读延迟：单 key Top100 vs 16 分片归并 Top100
	fmt.Println("\n== 3. 读 Top100 延迟：单 key vs 16 分片归并（各 200 轮）==")
	for s := 0; s < shards; s++ {
		rdb.Del(ctx, fmt.Sprintf("rank:hot:day:shard:%d", s))
	}
	shardKeys := make([]string, shards)
	for s := 0; s < shards; s++ {
		shardKeys[s] = fmt.Sprintf("rank:hot:day:shard:%d", s)
	}
	pipe = rdb.Pipeline()
	for i, r := range rows {
		pipe.ZAdd(ctx, shardKeys[i%shards], redis.Z{Score: r.score, Member: r.id})
		if (i+1)%1000 == 0 {
			_, err := pipe.Exec(ctx)
			must(err)
			pipe = rdb.Pipeline()
		}
	}
	if pipe.Len() > 0 {
		_, err := pipe.Exec(ctx)
		must(err)
	}
	wantTop := rdb.ZRevRange(ctx, dayKey, 0, 99).Val()
	var dSingle, dShard []time.Duration
	var shardTop []string
	for round := 0; round < 200; round++ {
		t := time.Now()
		got := rdb.ZRevRange(ctx, dayKey, 0, 99).Val()
		dSingle = append(dSingle, time.Since(t))
		if round == 0 {
			_ = got
		}
		t = time.Now()
		p := rdb.Pipeline()
		cmds := make([]*redis.ZSliceCmd, shards)
		for s := 0; s < shards; s++ {
			cmds[s] = p.ZRevRangeWithScores(ctx, shardKeys[s], 0, 99)
		}
		_, err := p.Exec(ctx)
		must(err)
		all := make([]redis.Z, 0, shards*100)
		for s := 0; s < shards; s++ {
			all = append(all, cmds[s].Val()...)
		}
		sort.Slice(all, func(i, j int) bool {
			if all[i].Score != all[j].Score {
				return all[i].Score > all[j].Score
			}
			return fmt.Sprint(all[i].Member) > fmt.Sprint(all[j].Member)
		})
		gotShard := make([]string, 100)
		for i := 0; i < 100 && i < len(all); i++ {
			gotShard[i] = fmt.Sprint(all[i].Member)
		}
		dShard = append(dShard, time.Since(t))
		if round == 0 {
			shardTop = gotShard
		}
	}
	same := true
	for i := range wantTop {
		if wantTop[i] != shardTop[i] {
			same = false
		}
	}
	fmt.Printf("单 key     P50 %v，P99 %v\n", percentile(dSingle, 0.50), percentile(dSingle, 0.99))
	fmt.Printf("16 分片归并 P50 %v，P99 %v（16 路 pipeline + 1600 条本地归并）\n", percentile(dShard, 0.50), percentile(dShard, 0.99))
	fmt.Printf("两种读法 Top100 完全一致: %v\n", same)

	// 4. 失败路径 1：指针切换顺序写错 → 读空榜
	fmt.Println("\n== 4. 失败路径：新榜还没建好就切指针 ==")
	rdb.Del(ctx, "rank:hot:day:20261219")
	rdb.Set(ctx, "rank:hot:current", dayKey, 0)
	cur := rdb.Get(ctx, "rank:hot:current").Val()
	fmt.Printf("正确：current=%s，ZCARD=%d，Top1=%v\n", cur, rdb.ZCard(ctx, cur).Val(), rdb.ZRevRange(ctx, cur, 0, 0).Val())
	rdb.Set(ctx, "rank:hot:current", "rank:hot:day:20261219", 0)
	cur = rdb.Get(ctx, "rank:hot:current").Val()
	fmt.Printf("写错：current=%s，ZCARD=%d，ZREVRANGE 返回=%v（线上表现：榜单空白）\n", cur, rdb.ZCard(ctx, cur).Val(), rdb.ZRevRange(ctx, cur, 0, 9).Val())
	// 正确切法：先建好新 key，再一次 SET 指针，旧 key 留 TTL 供回退。
	rdb.ZAdd(ctx, "rank:hot:day:20261219", redis.Z{Score: 999, Member: "c:000000999999"})
	rdb.Set(ctx, "rank:hot:current", "rank:hot:day:20261219", 0)
	rdb.Expire(ctx, dayKey, time.Hour)
	cur = rdb.Get(ctx, "rank:hot:current").Val()
	fmt.Printf("修正：先写新 key 再 SET 指针 → current=%s，ZCARD=%d，Top1=%v；旧 key TTL=%v\n",
		cur, rdb.ZCard(ctx, cur).Val(), rdb.ZRevRange(ctx, cur, 0, 0).Val(), rdb.TTL(ctx, dayKey).Val().Round(time.Second))

	// 5. 失败路径 2：刷榜冻结的 Lua 原子脚本
	fmt.Println("\n== 5. 失败路径：单内容增速异常 → 冻结展示值 ==")
	liveKey := "rank:live:20261218:10"
	rdb.Del(ctx, liveKey, "freeze:c:000000000001")
	rdb.ZAdd(ctx, liveKey, redis.Z{Score: 10, Member: "c:000000000001"})
	script := redis.NewScript(`
if redis.call('EXISTS', KEYS[2]) == 1 then
  return 0
end
redis.call('ZINCRBY', KEYS[1], ARGV[1], ARGV[2])
return 1`)
	run := func(label string) {
		res, err := script.Run(ctx, rdb, []string{liveKey, "freeze:c:000000000001"}, 1, "c:000000000001").Int()
		must(err)
		fmt.Printf("%s：脚本返回=%d，当前 ZSCORE=%.0f\n", label, res, rdb.ZScore(ctx, liveKey, "c:000000000001").Val())
	}
	run("未冻结时 +1")
	rdb.Set(ctx, "freeze:c:000000000001", "1", 10*time.Minute)
	run("冻结后  +1")
	rdb.Del(ctx, "freeze:c:000000000001")
	run("解冻后  +1")

	// 6. 可退：特性开关 + 指针回退
	fmt.Println("\n== 6. 可退：关榜单开关 + 指针回退到旧快照 ==")
	rdb.Set(ctx, "rank:hot:enabled", "0", 0)
	fmt.Printf("rank:hot:enabled=%s（读侧看到 0 就只回快照页）\n", rdb.Get(ctx, "rank:hot:enabled").Val())
	rdb.Set(ctx, "rank:hot:current", dayKey, 0)
	cur = rdb.Get(ctx, "rank:hot:current").Val()
	fmt.Printf("指针回退：current=%s，ZCARD=%d，Top1=%v\n", cur, rdb.ZCard(ctx, cur).Val(), rdb.ZRevRange(ctx, cur, 0, 0).Val())
}

func field(s, key string) string {
	prefix := key + ":"
	rest := s
	for len(rest) > 0 {
		i := 0
		for i < len(rest) && rest[i] != '\n' {
			i++
		}
		line := rest[:i]
		if len(line) > len(prefix) && line[:len(prefix)] == prefix {
			out := line[len(prefix):]
			for len(out) > 0 && (out[len(out)-1] == '\r' || out[len(out)-1] == ' ') {
				out = out[:len(out)-1]
			}
			return out
		}
		if i == len(rest) {
			break
		}
		rest = rest[i+1:]
	}
	return ""
}