package main

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

func main() {
	ctx := context.Background()
	rdb := redis.NewClient(&redis.Options{Addr: "localhost:6401"})
	defer rdb.Close()

	// 1) 创建：容量 10 万、误判率 1%（已存在则跳过）
	if err := rdb.Do(ctx, "BF.RESERVE", "pay:order:bloom", 0.01, 100000).Err(); err != nil {
		fmt.Println("BF.RESERVE:", err) // 已存在会报错：视为正常
	} else {
		fmt.Println("BF.RESERVE: OK")
	}

	// 2) 登记与查询
	fmt.Println("BF.ADD    :", rdb.Do(ctx, "BF.ADD", "pay:order:bloom", "order:1001").Val())
	fmt.Println("BF.EXISTS :", rdb.Do(ctx, "BF.EXISTS", "pay:order:bloom", "order:1001").Val())
	fmt.Println("BF.EXISTS :", rdb.Do(ctx, "BF.EXISTS", "pay:order:bloom", "order:missing").Val())

	// 3) 容量告警：Number of filters > 1 说明第一层容量已被突破，触发重建
	info, _ := rdb.Do(ctx, "BF.INFO", "pay:order:bloom", "FILTERS").Result()
	fmt.Println("FILTERS   :", info)

	// 4) 降级：布隆不可用（超时 / 重启中）时退回「放行回源」路径，不拦截业务
	rdb2 := redis.NewClient(&redis.Options{Addr: "localhost:6399", DialTimeout: 300 * time.Millisecond})
	defer rdb2.Close()
	start := time.Now()
	_, err := rdb2.Do(ctx, "BF.EXISTS", "pay:order:bloom", "order:1001").Result()
	fmt.Printf("布隆不可用模拟: err=%v, 耗时=%v -> 走放行回源\n", err != nil, time.Since(start).Round(time.Millisecond))
}
