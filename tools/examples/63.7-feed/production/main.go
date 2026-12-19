// 63.7 生产版：用真实 Redis 7.4.1 的 ZSET 做收件箱，演示 推 / 拉 / 推拉结合、
// 读时判定（删博、取关）、收件箱裁剪、大 V 扇出阻塞、Redis 不可用时的降级与回退。
//
// 起 Redis（一次性容器，停掉即删）：
//
//	docker run -d --name luban637-redis --rm -p 16379:6379 redis:7.4.1-alpine
//
// 跑：
//
//	go run . -addr 127.0.0.1:16379
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

const prefix = "luban637:" // 本轮实验的 key 前缀，结束只删自己的 key

type post struct {
	ID  string `json:"id"`
	TS  int    `json:"ts"`
	Who string `json:"who"`
}

var (
	// 作者 → 粉丝。A 有 3 粉（普通用户），V 有 4 粉（达到阈值 4，算大 V）
	fans = map[string][]string{
		"A": {"B", "C", "D"},
		"V": {"D", "E", "F", "G"},
	}
	// 用户 → 关注的人（与 fans 互为反向）
	following = map[string][]string{
		"B": {"A"}, "C": {"A"}, "D": {"A", "V"}, "E": {"V"}, "F": {"V"}, "G": {"V"},
	}
	posts = []post{
		{"feed:101", 1, "A"},
		{"feed:201", 2, "V"},
		{"feed:102", 3, "A"},
		{"feed:202", 4, "V"},
	}
)

func isBigV(who string, threshold int) bool { return len(fans[who]) >= threshold }

func authorOf(id string) string {
	for _, p := range posts {
		if p.ID == id {
			return p.Who
		}
	}
	return ""
}

func redisVersion(ctx context.Context, rdb *redis.Client) string {
	for _, line := range strings.Split(rdb.Info(ctx, "server").Val(), "\r\n") {
		if strings.HasPrefix(line, "redis_version:") {
			return strings.TrimPrefix(line, "redis_version:")
		}
	}
	return "unknown"
}

// reset 只清掉本程序前缀的 key，不碰库里的其它数据
func reset(ctx context.Context, rdb *redis.Client) int {
	var keys []string
	iter := rdb.Scan(ctx, 0, prefix+"*", 1000).Iterator()
	for iter.Next(ctx) {
		keys = append(keys, iter.Val())
	}
	for i := 0; i < len(keys); i += 1000 {
		j := i + 1000
		if j > len(keys) {
			j = len(keys)
		}
		rdb.Unlink(ctx, keys[i:j]...)
	}
	return len(keys)
}

func setupFollowing(ctx context.Context, rdb *redis.Client) {
	for me, list := range following {
		rdb.SAdd(ctx, prefix+"following:"+me, list)
	}
}

// publish 按 mode 发布一条：推 = 写进每个粉丝的收件箱；拉 = 只写发件箱。
func publish(ctx context.Context, rdb *redis.Client, p post, mode string, threshold int) int {
	if mode == "pull" || (mode == "mix" && isBigV(p.Who, threshold)) {
		rdb.ZAdd(ctx, prefix+"outbox:"+p.Who, redis.Z{Score: float64(p.TS), Member: p.ID})
		return 0
	}
	pipe := rdb.Pipeline()
	for _, f := range fans[p.Who] {
		pipe.ZAdd(ctx, prefix+"inbox:"+f, redis.Z{Score: float64(p.TS), Member: p.ID})
	}
	pipe.Exec(ctx)
	rdb.ZAdd(ctx, prefix+"outbox:"+p.Who, redis.Z{Score: float64(p.TS), Member: p.ID})
	return len(fans[p.Who])
}

// read 按“现场状态”读 me 的信息流：收件箱 + 仍关注的大 V 的发件箱，按时间倒序归并；
// 读时判定：已删的跳过、已取关的跳过（不回删任何收件箱）。
func read(ctx context.Context, rdb *redis.Client, me string, mode string, threshold int) []string {
	var items []redis.Z
	items = append(items, rdb.ZRevRangeWithScores(ctx, prefix+"inbox:"+me, 0, 19).Val()...)
	followees := rdb.SMembers(ctx, prefix+"following:"+me).Val()
	for _, who := range followees {
		if mode != "pull" && !isBigV(who, threshold) {
			continue
		}
		items = append(items, rdb.ZRevRangeWithScores(ctx, prefix+"outbox:"+who, 0, 19).Val()...)
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].Score > items[j].Score })
	out := make([]string, 0, len(items))
	for _, it := range items {
		id := fmt.Sprint(it.Member)
		if rdb.SIsMember(ctx, prefix+"deleted", id).Val() {
			continue // 已删：读时跳过
		}
		if !contains(followees, authorOf(id)) && authorOf(id) != me {
			continue // 已取关：读时跳过
		}
		out = append(out, id)
	}
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// loadSnapshot 读本地发件箱快照（生产里这是 MySQL 分库分表的发件箱）
func loadSnapshot(path string) []post {
	b, err := os.ReadFile(path)
	if err != nil {
		fmt.Println("快照读取失败：", err)
		return nil
	}
	var list []post
	json.Unmarshal(b, &list)
	return list
}

// readFromSnapshot 降级读：Redis 不可用时，用快照把所有关注的人的发件箱归并一遍
func readFromSnapshot(list []post, me string) []string {
	var mine []post
	for _, p := range list {
		if contains(following[me], p.Who) {
			mine = append(mine, p)
		}
	}
	sort.SliceStable(mine, func(i, j int) bool { return mine[i].TS > mine[j].TS })
	out := make([]string, 0, len(mine))
	for _, p := range mine {
		out = append(out, p.ID)
	}
	return out
}

func main() {
	addr := flag.String("addr", "127.0.0.1:16379", "Redis 地址")
	threshold := flag.Int("threshold", 4, "粉丝数 ≥ 阈值算大 V（示例缩到 4，真实系统 50 万）")
	mode := flag.String("mode", "mix", "push / pull / mix；-mode=pull 就是全量回退到拉模式的开关")
	stormN := flag.Int("storm", 1000000, "失败路径 1：大 V 同步扇出的粉丝数")
	downAddr := flag.String("down-addr", "127.0.0.1:16399", "失败路径 2：连不上的 Redis 地址")
	outboxPath := flag.String("outbox", "outbox.json", "发件箱快照路径（代替 MySQL 发件箱表）")
	flag.Parse()

	ctx := context.Background()
	rdb := redis.NewClient(&redis.Options{Addr: *addr})
	pong, err := rdb.Ping(ctx).Result()
	if err != nil {
		fmt.Println("连不上 Redis：", err)
		os.Exit(1)
	}
	fmt.Printf("【连】%s PING=%s redis_version=%s\n", *addr, pong, redisVersion(ctx, rdb))
	old := reset(ctx, rdb)
	setupFollowing(ctx, rdb)

	// ---------- 1. 推拉结合（mode=mix）发布 + 读 ----------
	fmt.Printf("【写】mode=%s threshold=%d（上一次实验残留清理 %d 个 key）\n", *mode, *threshold, old)
	for _, p := range posts {
		rows := publish(ctx, rdb, p, *mode, *threshold)
		if rows == 0 {
			fmt.Printf("  %s 发 %s → 达到阈值 %d，只写 outbox:%s（收件箱 +0 行）\n", p.Who, p.ID, *threshold, p.Who)
		} else {
			fmt.Printf("  %s 发 %s → 扇出进 %s 的收件箱（+%d 行）\n", p.Who, p.ID, strings.Join(fans[p.Who], "、"), rows)
		}
	}
	fmt.Printf("  ZCARD inbox:B=%d inbox:C=%d inbox:D=%d inbox:E=%d outbox:V=%d\n",
		rdb.ZCard(ctx, prefix+"inbox:B").Val(), rdb.ZCard(ctx, prefix+"inbox:C").Val(),
		rdb.ZCard(ctx, prefix+"inbox:D").Val(), rdb.ZCard(ctx, prefix+"inbox:E").Val(),
		rdb.ZCard(ctx, prefix+"outbox:V").Val())
	b, _ := json.MarshalIndent(posts, "", "  ")
	os.WriteFile(*outboxPath, b, 0o644)

	fmt.Println("【读】")
	fmt.Printf("  D：ZREVRANGE inbox:D 0 19 = %v；再补拉 V 的 outbox:V = %v\n",
		rdb.ZRevRange(ctx, prefix+"inbox:D", 0, 19).Val(), rdb.ZRevRange(ctx, prefix+"outbox:V", 0, 19).Val())
	for _, me := range []string{"B", "D", "E"} {
		fmt.Printf("  %s 的信息流 → %v\n", me, read(ctx, rdb, me, *mode, *threshold))
	}

	// ---------- 2. 收件箱裁剪 ----------
	trimKey := prefix + "inbox:trim"
	pipe := rdb.Pipeline()
	for i := 1; i <= 1005; i++ {
		pipe.ZAdd(ctx, trimKey, redis.Z{Score: float64(i), Member: fmt.Sprintf("feed:t%04d", i)})
	}
	pipe.Exec(ctx)
	before := rdb.ZCard(ctx, trimKey).Val()
	removed := rdb.ZRemRangeByRank(ctx, trimKey, 0, -1001).Val()
	after := rdb.ZCard(ctx, trimKey).Val()
	fmt.Printf("【裁】inbox:trim 写 1005 条 → ZREMRANGEBYRANK 0 -1001 删 %d 条 → ZCARD %d→%d，最老一条=%v，MEMORY USAGE=%d B\n",
		removed, before, after, rdb.ZRange(ctx, trimKey, 0, 0).Val(), rdb.MemoryUsage(ctx, trimKey, 0).Val())

	// ---------- 3. 失败路径 1：大 V 同步扇出阻塞 ----------
	t0 := time.Now()
	const batch = 1000
	for start := 0; start < *stormN; start += batch {
		pipe := rdb.Pipeline()
		for i := start; i < start+batch && i < *stormN; i++ {
			pipe.ZAdd(ctx, fmt.Sprintf("%sstorm:fan_%06d", prefix, i),
				redis.Z{Score: 1730000000000, Member: "feed:storm"})
		}
		pipe.Exec(ctx)
	}
	stormEl := time.Since(t0)
	t1 := time.Now()
	rdb.ZAdd(ctx, prefix+"outbox:stormV", redis.Z{Score: 1730000010000, Member: "feed:storm"})
	pullEl := time.Since(t1)
	fmt.Printf("【失败1】大 V 同步扇出 %d 个收件箱（pipeline %d/批）：%v；切拉后只写 outbox 1 行：%v；扇出后 DBSIZE=%d\n",
		*stormN, batch, stormEl.Round(time.Millisecond), pullEl.Round(time.Microsecond), rdb.DBSize(ctx).Val())

	// ---------- 4. 失败路径 2：收件箱 Redis 不可用 → 降级读发件箱 ----------
	bad := redis.NewClient(&redis.Options{Addr: *downAddr, DialTimeout: 300 * time.Millisecond})
	if err := bad.Ping(ctx).Err(); err != nil {
		fmt.Printf("【失败2】连收件箱 Redis(%s)：%v\n", *downAddr, err)
		fmt.Printf("  降级为实时拉模式：读本地发件箱快照 %s（生产是 MySQL 发件箱表）→ D 的信息流 %v\n",
			*outboxPath, readFromSnapshot(loadSnapshot(*outboxPath), "D"))
	}

	// ---------- 5. 读时判定：删博 + 取关（不回删收件箱） ----------
	rdb.SAdd(ctx, prefix+"deleted", "feed:101")
	rdb.SRem(ctx, prefix+"following:D", "V")
	fmt.Printf("【判】SADD deleted feed:101 + SREM following:D V（0 次回删）→ 重读 D：%v，inbox:D 仍有 %d 行，outbox:V 仍有 %d 行\n",
		read(ctx, rdb, "D", "mix", *threshold),
		rdb.ZCard(ctx, prefix+"inbox:D").Val(), rdb.ZCard(ctx, prefix+"outbox:V").Val())

	// ---------- 6. 可退：-mode=pull 全量切回拉模式 ----------
	cleaned := reset(ctx, rdb)
	setupFollowing(ctx, rdb)
	pullRows := 0
	for _, p := range posts {
		pullRows += publish(ctx, rdb, p, "pull", *threshold)
	}
	fmt.Printf("【退】-mode=pull：先清掉上一轮 %d 个 key，再发布 → 收件箱写入 %d 行 → 读 D（收件箱空，补拉 A、V 两个发件箱）：%v\n",
		cleaned, pullRows, read(ctx, rdb, "D", "pull", *threshold))

	left := reset(ctx, rdb)
	fmt.Printf("【清】本轮 key 已清理 %d 个\n", left)
}