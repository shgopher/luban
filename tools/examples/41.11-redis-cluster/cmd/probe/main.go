// 41.11 生产版实验⑥：单机实例上按秒量延迟分布，用来看 AOF 三种 fsync 档位的差别。
//
//	docker run --rm --net cn41 -v $PWD:/w -w /w alpine:3.20 /w/bin/c411-probe -addr=172.31.0.20:7000
package main

import (
	"context"
	"flag"
	"fmt"
	"sort"
	"time"

	"github.com/redis/go-redis/v9"
)

var ctx = context.Background()

func main() {
	addr := flag.String("addr", "172.31.0.20:7000", "实例地址")
	dur := flag.Duration("dur", 3*time.Second, "压多久")
	workers := flag.Int("w", 4, "并发数")
	label := flag.String("label", "", "本次测量的说明")
	flag.Parse()

	c := redis.NewClient(&redis.Options{Addr: *addr, PoolSize: *workers + 2})
	defer c.Close()

	var lat []time.Duration
	done := make(chan []time.Duration, *workers)
	deadline := time.Now().Add(*dur)
	for w := 0; w < *workers; w++ {
		go func(id int) {
			var mine []time.Duration
			i := 0
			for time.Now().Before(deadline) {
				t0 := time.Now()
				err := c.Set(ctx, fmt.Sprintf("k%d:%d", id, i), "0123456789abcdef", 0).Err()
				if err == nil {
					mine = append(mine, time.Since(t0))
				}
				i++
			}
			done <- mine
		}(w)
	}
	for w := 0; w < *workers; w++ {
		lat = append(lat, <-done...)
	}
	sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
	p := func(q float64) time.Duration { return lat[int(float64(len(lat)-1)*q)] }
	over := 0
	for _, d := range lat {
		if d > 10*time.Millisecond {
			over++
		}
	}
	fmt.Printf("%-26s 次数=%-7d p50=%-8v p99=%-9v max=%-10v 超过10ms=%d\n",
		*label, len(lat), p(0.50).Round(time.Microsecond), p(0.99).Round(time.Microsecond), lat[len(lat)-1].Round(time.Microsecond), over)
}
