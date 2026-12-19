package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	universe  = 1_000_000
	tagKey    = "aud:74.2:tag"
	uploadKey = "aud:74.2:upload"
	exclKey   = "aud:74.2:exclude"
	interKey = "aud:74.2:inter"
	unionKey = "aud:74.2:union"
	checkKey = "aud:74.2:excl_in_union"
	deliver  = "aud:74.2:deliver"
	ttl      = 30 * 24 * time.Hour
)

// lcg 与原理版完全相同：同一批设备、同一组数字，两层才能对得上。
func lcg(seed uint64) func() float64 {
	x := seed
	return func() float64 {
		x = x*6364136223846793005 + 1442695040888963407
		return float64(x>>11) / float64(1<<53)
	}
}

func count(b []bool) int {
	n := 0
	for _, v := range b {
		if v {
			n++
		}
	}
	return n
}

// requireKeys 是生产层的防线：BITOP 遇到不存在的 key 不会报错，
// 会把缺失的集合当空串算，结果悄悄变小。所以运算前必须显式查 EXISTS。
func requireKeys(ctx context.Context, rdb *redis.Client, keys ...string) error {
	n, err := rdb.Exists(ctx, keys...).Result()
	if err != nil {
		return err
	}
	if n != int64(len(keys)) {
		return fmt.Errorf("源人群包缺失：EXISTS=%d/%d（检查 TTL、过期或内存淘汰）", n, len(keys))
	}
	return nil
}

// seedBitmap 按设备下标写位图：SETBIT key offset 1 表示「这台设备在这个包里」。
func seedBitmap(ctx context.Context, rdb *redis.Client, key string, members []bool) (int, error) {
	pipe := rdb.Pipeline()
	batch, ops := 0, 0
	flush := func() error {
		if batch == 0 {
			return nil
		}
		_, err := pipe.Exec(ctx)
		batch = 0
		return err
	}
	for i, ok := range members {
		if !ok {
			continue
		}
		pipe.SetBit(ctx, key, int64(i), 1)
		ops++
		batch++
		if batch >= 10_000 {
			if err := flush(); err != nil {
				return ops, err
			}
		}
	}
	if err := flush(); err != nil {
		return ops, err
	}
	return ops, nil
}

func bitCount(ctx context.Context, rdb *redis.Client, key string) (int64, error) {
	return rdb.Do(ctx, "BITCOUNT", key).Int64()
}

func bitOp(ctx context.Context, rdb *redis.Client, op, dest string, keys ...string) error {
	args := append([]interface{}{"BITOP", op, dest}, toIfaces(keys)...)
	return rdb.Do(ctx, args...).Err()
}

func toIfaces(ss []string) []interface{} {
	out := make([]interface{}, len(ss))
	for i, s := range ss {
		out[i] = s
	}
	return out
}

func serverVersion(ctx context.Context, rdb *redis.Client) string {
	info, err := rdb.Info(ctx, "server").Result()
	if err != nil {
		return "unknown"
	}
	for _, line := range strings.Split(info, "\n") {
		if strings.HasPrefix(line, "redis_version:") {
			return strings.TrimSpace(strings.TrimPrefix(line, "redis_version:"))
		}
	}
	return "unknown"
}

func main() {
	skipSeed := flag.Bool("skip-seed", false, "不重写位图，只用 Redis 里已有的包做集合运算")
	flag.Parse()

	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "127.0.0.1:6379"
	}
	ctx := context.Background()
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	pong, err := rdb.Ping(ctx).Result()
	if err != nil {
		fmt.Fprintf(os.Stderr, "连接 Redis 失败（%s）：%v\n", addr, err)
		os.Exit(1)
	}
	fmt.Printf("连接 Redis %s：PING=%s，redis_version=%s\n", addr, pong, serverVersion(ctx, rdb))

	r := lcg(20261122)
	tag := make([]bool, universe)
	upload := make([]bool, universe)
	for i := 0; i < universe; i++ {
		if r() < 0.12 {
			tag[i] = true
		}
		if r() < 0.08 {
			upload[i] = true
		}
	}
	exclude := make([]bool, universe)
	for i := 0; i < universe; i++ {
		if upload[i] && r() < 0.25 {
			exclude[i] = true
		}
	}
	wantTag, wantUpload, wantExcl := count(tag), count(upload), count(exclude)
	wantInter, wantUnion, wantDeliver := 0, 0, 0
	for i := 0; i < universe; i++ {
		if tag[i] && upload[i] {
			wantInter++
		}
		if tag[i] || upload[i] {
			wantUnion++
		}
		if (tag[i] || upload[i]) && !exclude[i] {
			wantDeliver++
		}
	}

	if !*skipSeed {
		if err := rdb.Del(ctx, tagKey, uploadKey, exclKey, interKey, unionKey, checkKey, deliver).Err(); err != nil {
			fmt.Fprintf(os.Stderr, "清理旧 key 失败：%v\n", err)
			os.Exit(1)
		}
		total := 0
		for _, item := range []struct {
			key     string
			members []bool
		}{{tagKey, tag}, {uploadKey, upload}, {exclKey, exclude}} {
			n, err := seedBitmap(ctx, rdb, item.key, item.members)
			if err != nil {
				fmt.Fprintf(os.Stderr, "写位图 %s 失败：%v\n", item.key, err)
				os.Exit(1)
			}
			total += n
		}
		fmt.Printf("SETBIT 写入 %d 个 bit（pipeline 每批 10000 条）\n", total)
	}

	if err := requireKeys(ctx, rdb, tagKey, uploadKey, exclKey); err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %v\n", err)
		os.Exit(1)
	}
	if err := bitOp(ctx, rdb, "AND", interKey, tagKey, uploadKey); err != nil {
		fmt.Fprintf(os.Stderr, "BITOP AND 失败：%v\n", err)
		os.Exit(1)
	}
	if err := bitOp(ctx, rdb, "OR", unionKey, tagKey, uploadKey); err != nil {
		fmt.Fprintf(os.Stderr, "BITOP OR 失败：%v\n", err)
		os.Exit(1)
	}
	// 排除包是上传包的子集，上传包又在并集里，所以 E ⊆ union；
	// 对子集做 XOR 等价于「并集去掉排除包」：重叠的位 1 XOR 1 = 0，其余 1 XOR 0 = 1。
	// 若 E 不在 union 里，XOR 会把不该投的人加回来，所以先用 AND 校验子集关系。
	if err := bitOp(ctx, rdb, "AND", checkKey, unionKey, exclKey); err != nil {
		fmt.Fprintf(os.Stderr, "BITOP AND(subset check) 失败：%v\n", err)
		os.Exit(1)
	}
	checkN, err := bitCount(ctx, rdb, checkKey)
	if err != nil {
		fmt.Fprintf(os.Stderr, "BITCOUNT subset check 失败：%v\n", err)
		os.Exit(1)
	}
	if int(checkN) != wantExcl {
		fmt.Fprintf(os.Stderr, "ERROR: 排除包不是并集子集：命中 %d，排除包应有 %d；停止切换\n", checkN, wantExcl)
		os.Exit(1)
	}
	if err := bitOp(ctx, rdb, "XOR", deliver, unionKey, exclKey); err != nil {
		fmt.Fprintf(os.Stderr, "BITOP XOR(deliver) 失败：%v\n", err)
		os.Exit(1)
	}
	for _, k := range []string{tagKey, uploadKey, exclKey, interKey, unionKey, deliver} {
		if err := rdb.Expire(ctx, k, ttl).Err(); err != nil {
			fmt.Fprintf(os.Stderr, "EXPIRE %s 失败：%v\n", k, err)
			os.Exit(1)
		}
	}
	_ = rdb.Del(ctx, checkKey).Err()

	type check struct {
		name string
		key  string
		want int
	}
	checks := []check{
		{"标签包", tagKey, wantTag},
		{"上传包", uploadKey, wantUpload},
		{"交集", interKey, wantInter},
		{"并集", unionKey, wantUnion},
		{"排除包", exclKey, wantExcl},
		{"可投放", deliver, wantDeliver},
	}
	fmt.Println("EXISTS 3 个源 key = 3")
	fmt.Printf("排除包 ⊆ 并集校验：%d == %d\n", checkN, wantExcl)
	okAll := true
	for _, c := range checks {
		got, err := bitCount(ctx, rdb, c.key)
		if err != nil {
			fmt.Fprintf(os.Stderr, "BITCOUNT %s 失败：%v\n", c.key, err)
			os.Exit(1)
		}
		match := "OK"
		if int(got) != c.want {
			match = fmt.Sprintf("MISMATCH（原理版 %d）", c.want)
			okAll = false
		}
		fmt.Printf("BITCOUNT %-20s = %7d  %s\n", c.key, got, match)
	}
	if !okAll {
		fmt.Fprintln(os.Stderr, "ERROR: 生产版与原理版数字不一致，停止切换")
		os.Exit(1)
	}
	fmt.Printf("校验：生产版 6 项计数与原理版一致（%.1f%% = %d / %d）\n",
		float64(wantDeliver)/universe*100, wantDeliver, universe)

	strlen, _ := rdb.StrLen(ctx, unionKey).Result()
	ttlVal, _ := rdb.TTL(ctx, tagKey).Result()
	fmt.Printf("STRLEN %s = %d 字节（约 %.1f KiB）；TTL %s = %v\n",
		unionKey, strlen, float64(strlen)/1024, tagKey, ttlVal.Truncate(time.Second))

	fmt.Println("\n=== 匹配率：以可投放人数为基数（量级以官方文档为准）===")
	for _, m := range []struct {
		id   string
		rate float64
	}{
		{"手机号哈希", 0.55},
		{"OAID / Android", 0.70},
		{"IDFA / iOS（ATT 后）", 0.15},
		{"设备号 + IP 兜底", 0.35},
	} {
		fmt.Printf("%-22s 匹配率 %2.0f%% → 最终可投 %7d 人\n",
			m.id, m.rate*100, int(float64(wantDeliver)*m.rate))
	}
}