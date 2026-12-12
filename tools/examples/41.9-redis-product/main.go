package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/redis/go-redis/v9"
)

// 对着真实 Redis 8.x 跑一组内存结构与单线程行为实验。
// 程序会 FLUSHALL 并临时改 maxmemory / maxmemory-policy，只对一次性实验实例跑。
// 跑完会把 maxmemory 清零、策略恢复 noeviction 并清库（可退）。

var (
	ctx = context.Background()
	val = string(make([]byte, 32)) // 32 字节的 value，模拟小对象
)

func usedMemory(r *redis.Client) int64 {
	s, _ := r.Info(ctx, "memory").Result()
	return parseField(s, "used_memory:")
}

func parseField(s, key string) int64 {
	var n int64
	start := 0
	for {
		i := indexOf(s[start:], key)
		if i < 0 {
			return n
		}
		i += start + len(key)
		j := i
		for j < len(s) && s[j] >= '0' && s[j] <= '9' {
			j++
		}
		if j > i {
			fmt.Sscanf(s[i:j], "%d", &n)
		}
		start = j
	}
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func main() {
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "127.0.0.1:6399"
	}
	r := redis.NewClient(&redis.Options{Addr: addr})
	if err := r.Ping(ctx).Err(); err != nil {
		fmt.Println("连不上 Redis：", err)
		return
	}
	defer func() { // 可退：恢复实例状态
		r.ConfigSet(ctx, "maxmemory", "0")
		r.ConfigSet(ctx, "maxmemory-policy", "noeviction")
		r.FlushAll(ctx)
	}()

	// ① 独立 key 的每条内存开销（管线写入，与 41.5 同口径）
	r.FlushAll(ctx)
	before := usedMemory(r)
	pipe := r.Pipeline()
	for i := 0; i < 10000; i++ {
		pipe.Set(ctx, fmt.Sprintf("stat:%09d", i), val, 0)
	}
	pipe.Exec(ctx)
	perKey := float64(usedMemory(r)-before) / 10000
	fmt.Printf("== ① 1 万个独立 key（key 14 字节 + value 32 字节）==\n")
	fmt.Printf("内存增量 / 10000 = %.1f B/key\n\n", perKey)

	// ② 同样数据装进 100 个 hash（listpack 紧凑编码）
	r.FlushAll(ctx)
	before = usedMemory(r)
	pipe = r.Pipeline()
	for h := 0; h < 100; h++ {
		for f := 0; f < 100; f++ {
			pipe.HSet(ctx, fmt.Sprintf("h:%03d", h), fmt.Sprintf("f:%03d", f), val)
		}
	}
	pipe.Exec(ctx)
	enc, _ := r.ObjectEncoding(ctx, "h:000").Result()
	perField := float64(usedMemory(r)-before) / 10000
	fmt.Printf("== ② 同样 1 万条装进 100 个 hash（每个 100 field）==\n")
	fmt.Printf("h:000 的内部编码 = %s\n", enc)
	fmt.Printf("内存增量 / 10000 = %.1f B/field\n\n", perField)

	// ③ 每条 TTL 的额外开销（12 万条，与 41.5 的口径一致）
	// 方法：同一批 key 跑两遍——一遍不带 TTL、一遍写入时带 TTL——各自沉降到稳态再量差值。
	// 注意 key 用短名（t:%d，与 41.5 相同）：长 key 的基础分配里有分配器尺寸档位的空闲余量，
	// TTL 元数据的增量会被部分吸收，读数会明显偏低（README「会漂的数字」有说明）。
	r.FlushAll(ctx)
	const ttlN = 120000
	writeBatch := func(withTTL bool) int64 {
		pipe = r.Pipeline()
		for i := 0; i < ttlN; i++ {
			key := fmt.Sprintf("t:%d", i)
			if withTTL {
				pipe.Set(ctx, key, val, time.Hour)
			} else {
				pipe.Set(ctx, key, val, 0)
			}
		}
		pipe.Exec(ctx)
		for pass := 0; pass < 2; pass++ { // 沉降：让 rehash 走完、内存落到稳态
			pipe = r.Pipeline()
			for i := 0; i < ttlN; i++ {
				key := fmt.Sprintf("t:%d", i)
				if withTTL {
					pipe.Expire(ctx, key, time.Hour)
				} else {
					pipe.Exists(ctx, key)
				}
			}
			pipe.Exec(ctx)
		}
		return usedMemory(r)
	}
	perTTL := float64(writeBatch(true)-writeBatch(false)) / ttlN
	fmt.Printf("== ③ 12 万个短 key（t:N）：带 TTL 与不带 TTL 两组（完全沉降后）==\n")
	fmt.Printf("每条 TTL 的稳态开销 = %.1f B/key\n\n", perTTL)

	// ④ 大 hash 的 HGETALL 有多慢（单线程会被它卡住）
	r.FlushAll(ctx)
	pipe = r.Pipeline()
	for f := 0; f < 100000; f++ {
		pipe.HSet(ctx, "big:hash", fmt.Sprintf("f:%d", f), val)
	}
	pipe.Exec(ctx)
	enc, _ = r.ObjectEncoding(ctx, "big:hash").Result()
	r.HGetAll(ctx, "big:hash") // 预热一次
	var times []time.Duration
	for i := 0; i < 5; i++ {
		t0 := time.Now()
		n := len(r.HGetAll(ctx, "big:hash").Val())
		times = append(times, time.Since(t0))
		if i == 0 {
			fmt.Printf("== ④ 10 万 field 的大 hash HGETALL（编码 %s，共 %d 条）==\n", enc, n)
		}
	}
	minT, sum := times[0], time.Duration(0)
	for _, t := range times {
		if t < minT {
			minT = t
		}
		sum += t
	}
	fmt.Printf("单次 HGETALL：最快 %v，5 次平均 %v\n", minT.Round(time.Microsecond), (sum / 5).Round(time.Microsecond))

	// ⑤ maxmemory 8MB + allkeys-lfu：写满之后淘汰真的在发生
	r.FlushAll(ctx)
	r.ConfigSet(ctx, "maxmemory-policy", "allkeys-lfu")
	r.ConfigSet(ctx, "maxmemory", "8mb")
	evictBefore := parseField(mustInfo(r, "stats"), "evicted_keys:")
	for i := 0; i < 200000; i++ {
		r.Set(ctx, fmt.Sprintf("k:%d", i), val, 0)
	}
	evicted := parseField(mustInfo(r, "stats"), "evicted_keys:") - evictBefore
	dbsize, _ := r.DBSize(ctx).Result()
	fmt.Printf("\n== ⑤ maxmemory 8mb + allkeys-lfu，写 20 万个 key ==\n")
	fmt.Printf("保留 %d 个，淘汰 %d 个，used_memory = %s\n",
		dbsize, evicted, readLine(mustInfo(r, "memory"), "used_memory_human:"))

	// ⑥ 失败路径：换成 noeviction 后，继续写直到返回真实错误
	r.ConfigSet(ctx, "maxmemory-policy", "noeviction")
	dbsize, _ = r.DBSize(ctx).Result()
	var oomErr error
	writes := 0
	for i := 0; i < 20000; i++ {
		if err := r.Set(ctx, fmt.Sprintf("overflow:%d", i), val, 0).Err(); err != nil {
			oomErr = err
			break
		}
		writes++
	}
	used := parseField(mustInfo(r, "memory"), "used_memory:")
	fmt.Printf("\n== ⑥ 同样的内存压力换成 noeviction ==\n")
	fmt.Printf("换策略时 DBSIZE=%d，之后又成功写入 %d 个才撞上限（used_memory=%d 字节，maxmemory=%d 字节）\n",
		dbsize, writes, used, 8*1024*1024)
	fmt.Printf("真实报错：%v\n", oomErr)
}

func mustInfo(r *redis.Client, section string) string {
	s, err := r.Info(ctx, section).Result()
	if err != nil {
		panic(err)
	}
	return s
}

func readLine(s, key string) string {
	for _, line := range splitLines(s) {
		if len(line) > len(key) && line[:len(key)] == key {
			return line[len(key):]
		}
	}
	return "?"
}

func splitLines(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			out = append(out, trimCR(s[start:i]))
			start = i + 1
		}
	}
	if start < len(s) {
		out = append(out, trimCR(s[start:]))
	}
	return out
}

func trimCR(s string) string {
	if len(s) > 0 && s[len(s)-1] == '\r' {
		return s[:len(s)-1]
	}
	return s
}
