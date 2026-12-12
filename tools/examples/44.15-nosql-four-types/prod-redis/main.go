// 生产版 KV：Go 程序连真实 Redis，重复“按 key 取”和“按字段查”的差别。
// 前置：docker run -d --name luban4415-redis -p 16379:6379 redis:7.4-alpine redis-server --save '' --appendonly no
// 运行：go run .
package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/redis/go-redis/v9"
)

func main() {
	ctx := context.Background()
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:16379"})
	defer rdb.Close()

	if err := rdb.Set(ctx, "order:o4", "u2|i3", 0).Err(); err != nil {
		fmt.Fprintln(os.Stderr, "SET 失败：", err)
		os.Exit(1)
	}
	v, err := rdb.Get(ctx, "order:o4").Result()
	fmt.Printf("GET order:o4 = %q, err=%v\n", v, err)

	// Redis 不知道 value 里有什么；“按用户查”只能遍历 key 再自己拆 value。
	keys, err := rdb.Keys(ctx, "order:*").Result()
	fmt.Printf("KEYS order:* = %v, err=%v\n", keys, err)
	hit := 0
	for _, k := range keys {
		val, _ := rdb.Get(ctx, k).Result()
		if strings.HasPrefix(val, "u1|") {
			hit++
		}
	}
	fmt.Printf("在应用层过滤出 u1 的订单：%d 笔（扫描了 %d 个 key）\n", hit, len(keys))

	err = rdb.HGet(ctx, "user:u1", "orders").Err()
	fmt.Printf("HGET user:u1 orders 的错误：%v\n", err)
}
