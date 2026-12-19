// 热点写实测：单 ZSet key vs 16 个分片 key，同样 20 万次 ZINCRBY、8 并发。
// 运行：go run ./cmd/hotkey
package main

import (
	"context"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	addr    = "127.0.0.1:16395"
	total   = 200000
	shards  = 16
	workers = 8
)

func main() {
	ctx := context.Background()
	rdb := redis.NewClient(&redis.Options{Addr: addr, PoolSize: 32})
	defer rdb.Close()
	if err := rdb.Ping(ctx).Err(); err != nil {
		fmt.Println("ERR:", err)
		os.Exit(1)
	}
	run := func(label string, sharded bool) {
		keys := []string{"rank:hot:bench:single"}
		for s := 0; s < shards; s++ {
			keys = append(keys, fmt.Sprintf("rank:hot:bench:shard:%d", s))
		}
		rdb.Del(ctx, keys...)
		keyOf := func(i int) string {
			if sharded {
				return fmt.Sprintf("rank:hot:bench:shard:%d", i%shards)
			}
			return "rank:hot:bench:single"
		}
		t0 := time.Now()
		var wg sync.WaitGroup
		var n atomic.Int64
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func(w int) {
				defer wg.Done()
				for i := w; i < total; i += workers {
					_ = rdb.ZIncrBy(ctx, keyOf(i), 1, fmt.Sprintf("c:%012d", i%5000+1)).Err()
					n.Add(1)
				}
			}(w)
		}
		wg.Wait()
		d := time.Since(t0)
		fmt.Printf("%-8s %d 次 ZINCRBY，耗时 %v，吞吐 %.0f 次/s\n", label, n.Load(), d, float64(n.Load())/d.Seconds())
	}
	fmt.Println("== 热 key 写：单 ZSet vs 16 分片（20 万次 ZINCRBY，8 并发）==")
	run("单key", false)
	run("16分片", true)
}