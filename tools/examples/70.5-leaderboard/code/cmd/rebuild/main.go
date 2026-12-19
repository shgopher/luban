// 刷榜后的清洗与重算实测：
// 写侧先冻结展示；结算时剔除异常账号的互动，从可信状态重算 heat，写新 key 再切指针。
// 运行：go run ./cmd/rebuild
package main

import (
	"context"
	"fmt"
	"math"
	"os"
	"time"

	"github.com/redis/go-redis/v9"
)

const addr = "127.0.0.1:16395"

type content struct {
	id       string
	likes    int // 可信赞（已剔除异常账号）
	comments int
	ageHours float64
}

// fakeLikes 是其中一个异常账号刷的赞；清洗后要从输入里扣掉。
var fakeLikes = map[string]int{"c:000000000001": 0, "c:000000000002": 90, "c:000000000003": 0}

func heat(likes, comments int, ageHours float64) float64 {
	return (float64(likes) + 3*float64(comments)) / math.Pow(ageHours+2, 1.5)
}

func main() {
	ctx := context.Background()
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	defer rdb.Close()
	if err := rdb.Ping(ctx).Err(); err != nil {
		fmt.Println("ERR:", err)
		os.Exit(1)
	}
	oldKey, newKey := "rank:hot:day:20261218", "rank:hot:day:20261218:rebuilt"
	rdb.Del(ctx, oldKey, newKey, "rank:hot:current")
	rdb.Set(ctx, "rank:hot:current", oldKey, 0)

	items := []content{
		{id: "c:000000000001", likes: 100, comments: 10, ageHours: 2},
		{id: "c:000000000002", likes: 30, comments: 5, ageHours: 1}, // 另有 90 个刷赞
		{id: "c:000000000003", likes: 80, comments: 2, ageHours: 0.5},
	}
	// 结算前的旧榜：把刷赞也算进去。
	for _, it := range items {
		s := heat(it.likes+fakeLikes[it.id], it.comments, it.ageHours)
		rdb.ZAdd(ctx, oldKey, redis.Z{Score: s, Member: it.id})
	}
	fmt.Println("== 清洗前：旧榜把 90 个刷赞算进去 ==")
	for i, z := range rdb.ZRevRangeWithScores(ctx, oldKey, 0, -1).Val() {
		fmt.Printf("  #%d %s %.2f\n", i+1, z.Member, z.Score)
	}

	// 结算：剔除异常账号互动后，用同一公式重算每条内容。
	fmt.Println("== 清洗并重算：剔除异常账号的 90 个赞，同一公式重建到新 key ==")
	for _, it := range items {
		s := heat(it.likes, it.comments, it.ageHours)
		rdb.ZAdd(ctx, newKey, redis.Z{Score: s, Member: it.id})
	}
	for i, z := range rdb.ZRevRangeWithScores(ctx, newKey, 0, -1).Val() {
		fmt.Printf("  #%d %s %.2f\n", i+1, z.Member, z.Score)
	}

	// 原子切指针，旧 key 留 TTL 供回退。
	rdb.Set(ctx, "rank:hot:current", newKey, 0)
	rdb.Expire(ctx, oldKey, time.Hour)
	cur := rdb.Get(ctx, "rank:hot:current").Val()
	fmt.Printf("切指针后 current=%s，Top1=%v；旧 key TTL=%v（可回退）\n",
		cur, rdb.ZRevRange(ctx, cur, 0, 0).Val(), rdb.TTL(ctx, oldKey).Val().Round(time.Second))
}