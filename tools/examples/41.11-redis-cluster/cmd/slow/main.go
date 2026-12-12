// 41.11 生产版实验⑤：在单机实例上量「一条命令能有多慢」。
// 填一个 10 万 field 的 hash，分别量 HGETALL / HSCAN 分批 / DEL / UNLINK。
//
//	docker run --rm --net cn41 -v $PWD:/w -w /w alpine:3.20 /w/bin/c411-slow -addr=172.31.0.20:7000
package main

import (
	"context"
	"flag"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

var ctx = context.Background()

func main() {
	addr := flag.String("addr", "172.31.0.20:7000", "单机 Redis 地址")
	n := flag.Int("n", 100000, "hash 的 field 数")
	flag.Parse()

	c := redis.NewClient(&redis.Options{Addr: *addr})
	defer c.Close()
	c.FlushDB(ctx)

	fill := func(key string) time.Duration {
		t0 := time.Now()
		for batch := 0; batch < *n/1000; batch++ {
			pipe := c.Pipeline()
			for i := 0; i < 1000; i++ {
				pipe.HSet(ctx, key, fmt.Sprintf("f%d", batch*1000+i), strings.Repeat("v", 16))
			}
			pipe.Exec(ctx)
		}
		return time.Since(t0)
	}

	// O(N) 读：同一条命令连测三次，看漂移
	fill("big")
	for i := 1; i <= 3; i++ {
		t0 := time.Now()
		vals, err := c.HGetAll(ctx, "big").Result()
		fmt.Printf("HGETALL 第 %d 次：取回 %d 个 field，客户端侧耗时 %v（err=%v）\n",
			i, len(vals), time.Since(t0).Round(time.Microsecond), err)
	}

	// 分批扫描：每条命令只碰 1000 个 field
	var cur uint64
	batches := 0
	var worst time.Duration
	for {
		tb := time.Now()
		_, next, err := c.HScan(ctx, "big", cur, "*", 1000).Result()
		if err != nil {
			break
		}
		if d := time.Since(tb); d > worst {
			worst = d
		}
		batches++
		cur = next
		if cur == 0 {
			break
		}
	}
	fmt.Printf("HSCAN 分 %d 批扫完（每批 1000 个 field），单批最长 %v\n", batches, worst.Round(time.Microsecond))

	// 同步删除 vs 后台删除：各测三次
	for i := 1; i <= 3; i++ {
		key := fmt.Sprintf("del%d", i)
		fill(key)
		t0 := time.Now()
		c.Del(ctx, key)
		fmt.Printf("DEL 第 %d 次：删除 10 万 field 的 key，耗时 %v\n", i, time.Since(t0).Round(time.Microsecond))
	}
	for i := 1; i <= 3; i++ {
		key := fmt.Sprintf("un%d", i)
		fill(key)
		t0 := time.Now()
		c.Unlink(ctx, key)
		fmt.Printf("UNLINK 第 %d 次：只摘链，耗时 %v\n", i, time.Since(t0).Round(time.Microsecond))
	}
	time.Sleep(50 * time.Millisecond) // 给后台线程一点时间把内存还回去

	// 慢日志：阈值已在前面用 CONFIG SET 调到 5ms，看客户端视角记了什么
	entries, _ := c.SlowLogGet(ctx, 10).Result()
	fmt.Printf("\nSLOWLOG 最近 %d 条（阈值 5ms）：\n", len(entries))
	for _, e := range entries {
		args := strings.Join(e.Args, " ")
		if len(args) > 40 {
			args = args[:40] + "..."
		}
		fmt.Printf("  %v 前  %6.1fms  %s\n", e.Time.Format("15:04:05"), float64(e.Duration.Microseconds())/1000, args)
	}
}
