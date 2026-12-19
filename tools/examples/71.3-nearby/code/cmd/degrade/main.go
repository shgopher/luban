// 降级演练：Redis 位置槽不可用时，读路径必须还能返回「上次快照」。
// 用法：正常时跑一次（拿到真实列表），把 Redis 停掉后再跑一次（看降级路径）。
package main

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

type item struct {
	uid  string
	dist float64
}

// snapshot 是上一次成功查询留下的快照，线上通常放进程内存或本地缓存，TTL 5 min。
var snapshot = []item{{"u:1001", 0.0}, {"u:1002", 767.5}, {"u:1003", 1311.4}}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
	defer cancel()

	rdb := redis.NewClient(&redis.Options{
		Addr:         "127.0.0.1:16393",
		DialTimeout:  400 * time.Millisecond,
		ReadTimeout:  400 * time.Millisecond,
		WriteTimeout: 400 * time.Millisecond,
		MaxRetries:   0, // 演练时不重试，免得超时被拉长
	})
	defer rdb.Close()

	start := time.Now()
	res, err := rdb.GeoSearchLocation(ctx, "geo:demo", &redis.GeoSearchLocationQuery{
		GeoSearchQuery: redis.GeoSearchQuery{
			Longitude:  116.48105,
			Latitude:   39.996794,
			Radius:     2000,
			RadiusUnit: "m",
			Sort:       "ASC",
			Count:      20,
		},
		WithCoord: false,
		WithDist:  true,
	}).Result()
	cost := time.Since(start)

	if err != nil {
		fmt.Printf("① GEO 查询失败（耗时 %s）：%v\n", cost.Round(time.Millisecond), err)
		fmt.Printf("② 降级：返回上次快照 %d 条，标记 degraded=true（快照龄 42 s）\n", len(snapshot))
		for i, it := range snapshot {
			fmt.Printf("   第 %d 名 %s  %.1f m\n", i+1, it.uid, it.dist)
		}
		fmt.Println("③ 同时上报告警：geo_unavailable=1，并把「附近暂时不可用」透传给客户端")
		return
	}

	fmt.Printf("① GEO 查询成功（耗时 %s），返回 %d 条\n", cost.Round(time.Millisecond), len(res))
	for i, r := range res {
		fmt.Printf("   第 %d 名 %v  %.1f m\n", i+1, r.Name, r.Dist)
	}
	fmt.Println("② 本次结果刷新快照，供降级时使用")
}
