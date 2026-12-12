// 41.11 生产版实验②：用 go-redis 的集群客户端，在槽迁移的过程中持续读写。
// 它自己会处理 MOVED / ASK，所以业务代码里看不到重定向——这正是要用集群客户端的原因。
//
//	docker run --rm --net cn41 -v $PWD:/w -w /w alpine:3.20 /w/c411-goredis -dur=5s
package main

import (
	"context"
	"flag"
	"fmt"
	"math/rand"
	"sort"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

var ctx = context.Background()

func main() {
	addrs := []string{"172.31.0.10:7000", "172.31.0.11:7000", "172.31.0.12:7000"}
	dur := flag.Duration("dur", 5*time.Second, "压多久")
	workers := flag.Int("w", 8, "并发 goroutine 数")
	prefix := flag.String("prefix", "load:", "key 前缀")
	flag.Parse()

	c := redis.NewClusterClient(&redis.ClusterOptions{Addrs: addrs})
	defer c.Close()

	var mu sync.Mutex
	var okN, errN, movedN int
	var lat []time.Duration
	errs := map[string]int{}

	deadline := time.Now().Add(*dur)
	var wg sync.WaitGroup
	for w := 0; w < *workers; w++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			rnd := rand.New(rand.NewSource(int64(id)))
			for time.Now().Before(deadline) {
				k := fmt.Sprintf("%s%d", *prefix, rnd.Intn(500)) // 500 个 key 撒在多个槽上
				t0 := time.Now()
				var err error
				if rnd.Intn(2) == 0 {
					err = c.Set(ctx, k, "v", time.Minute).Err()
				} else {
					_, err = c.Get(ctx, k).Result()
				}
				d := time.Since(t0)
				mu.Lock()
				lat = append(lat, d)
				if err != nil {
					errN++
					msg := err.Error()
					if len(msg) > 60 {
						msg = msg[:60]
					}
					errs[msg]++
				} else {
					okN++
				}
				mu.Unlock()
			}
		}(w)
	}
	wg.Wait()

	sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
	p := func(q float64) time.Duration {
		if len(lat) == 0 {
			return 0
		}
		return lat[int(float64(len(lat)-1)*q)]
	}
	fmt.Printf("成功 %d 次  失败 %d 次  共 %d 次\n", okN, errN, okN+errN)
	fmt.Printf("延迟 p50=%v p99=%v max=%v\n", p(0.50), p(0.99), lat[len(lat)-1])
	for m, n := range errs {
		fmt.Printf("  错误 ×%d: %s\n", n, m)
	}
	_ = movedN
}
