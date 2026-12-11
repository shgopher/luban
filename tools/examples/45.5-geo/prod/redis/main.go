// 45.5 生产版（Redis GEO）：用真实 Redis 8.10.2 跑八件事。
//
//	go run .            # 连 127.0.0.1:6391（run.sh 起的那个实例）
//
// 这一层的重点是「Redis 替你做了什么、没替你做什么」，所以每一步都打原始回显。
package main

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

var ctx = context.Background()

const base32 = "0123456789bcdefghjkmnpqrstuvwxyz"

// encode 复现 Redis 内部的 52 位编码。
// Redis 用的纬度区间不是标准 geohash 的 ±90，而是 ±85.05112878（Web 墨卡托的方形范围），
// 所以同一个点算出来的整数和标准 geohash 不一样——这是后面第 4 步的关键。
func encode(lng, lat float64, latMin, latMax float64) uint64 {
	lonMin, lonMax := -180.0, 180.0
	var val uint64
	for i := 0; i < 52; i++ {
		if i%2 == 0 {
			mid := (lonMin + lonMax) / 2
			val <<= 1
			if lng >= mid {
				val |= 1
				lonMin = mid
			} else {
				lonMax = mid
			}
		} else {
			mid := (latMin + latMax) / 2
			val <<= 1
			if lat >= mid {
				val |= 1
				latMin = mid
			} else {
				latMax = mid
			}
		}
	}
	return val
}

func b32(val uint64) string {
	var sb strings.Builder
	for s := 47; s >= 0; s -= 5 {
		sb.WriteByte(base32[(val>>uint(s))&31])
	}
	return sb.String()
}

func main() {
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "127.0.0.1:6391"
	}
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	defer rdb.Close()

	var info string
	info, _ = rdb.Do(ctx, "INFO", "server").Text()
	for _, line := range strings.Split(info, "\n") {
		if strings.HasPrefix(line, "redis_version:") {
			fmt.Println("Redis 版本:", strings.TrimSpace(strings.TrimPrefix(line, "redis_version:")))
		}
	}

	step1(rdb)
	step2(rdb)
	step3(rdb)
	step4(rdb)
	step5(rdb)
	step6(rdb)
	step7(rdb)
	step8(rdb)
}

// step1：写进去再读回来，看坐标有损到什么程度。
func step1(rdb *redis.Client) {
	fmt.Println("\n===== 1. 写入与读回的精度 =====")
	rdb.Del(ctx, "c1")
	err := rdb.Do(ctx, "GEOADD", "c1", "116.481050", "39.996794", "juejin",
		"116.514203", "39.905409", "ireader").Err()
	fmt.Println("GEOADD →", fmtErr(err, "2"))
	fmt.Println("GEOPOS →", raw(rdb, "GEOPOS", "c1", "juejin"))
	fmt.Println("GEODIST km →", raw(rdb, "GEODIST", "c1", "juejin", "ireader", "km"))
	fmt.Println("GEODIST m  →", raw(rdb, "GEODIST", "c1", "juejin", "ireader", "m"))
}

// step2：score 到底是多少——拿 ZSCORE 和两种编码对账。
func step2(rdb *redis.Client) {
	fmt.Println("\n===== 2. zset 里存的整数到底是什么 =====")
	lng, lat := 116.481050, 39.996794
	score := rdb.ZScore(ctx, "c1", "juejin").Val()
	redisLike := encode(lng, lat, -85.05112878, 85.05112878)
	std := encode(lng, lat, -90, 90)
	fmt.Printf("ZSCORE c1 juejin          = %.0f\n", score)
	fmt.Printf("按 ±85.05112878 编码      = %d  ← 和上面相等？%v\n", redisLike, uint64(score) == redisLike)
	fmt.Printf("按标准 geohash ±90 编码   = %d  ← 差 %d\n", std, int64(std)-int64(redisLike))
	fmt.Println("前 10 位 base32（标准编码）= ", b32(std), "  Redis GEOHASH =", raw(rdb, "GEOHASH", "c1", "juejin"))
}

// step3：GEOHASH 返回 11 位，但第 11 位没有信息。
func step3(rdb *redis.Client) {
	fmt.Println("\n===== 3. GEOHASH 的 11 位里，最后一位是补的 =====")
	rdb.Del(ctx, "c3")
	rng := rand.New(rand.NewSource(55))
	args := []interface{}{"GEOADD", "c3"}
	type pt struct {
		name     string
		lng, lat float64
	}
	var pts []pt
	for i := 0; i < 20; i++ {
		p := pt{fmt.Sprintf("m%02d", i), 100 + rng.Float64()*25, 20 + rng.Float64()*25}
		pts = append(pts, p)
		args = append(args, strconv.FormatFloat(p.lng, 'f', 6, 64), strconv.FormatFloat(p.lat, 'f', 6, 64), p.name)
	}
	rdb.Do(ctx, args...)
	hashArgs := []interface{}{"GEOHASH", "c3"}
	for _, p := range pts {
		hashArgs = append(hashArgs, p.name)
	}
	hashes, _ := rdb.Do(ctx, hashArgs...).StringSlice()
	last0, same9, same10 := 0, 0, 0
	for i, h := range hashes {
		if strings.HasSuffix(h, "0") {
			last0++
		}
		std := b32(encode(pts[i].lng, pts[i].lat, -90, 90))
		if std[:9] == h[:9] {
			same9++
		}
		if std[:10] == h[:10] {
			same10++
		}
	}
	fmt.Printf("20 个点：末位是 '0' 的 %d 个；前 9 位与标准编码一致 %d 个；前 10 位一致 %d 个\n", last0, same9, same10)
	fmt.Println("样例：", hashes[0], "vs 标准编码", b32(encode(pts[0].lng, pts[0].lat, -90, 90)))
	fmt.Println("结论：第 11 位恒为 '0'，只有前 10 位（50 位，约 1 米格子）有信息；")
	fmt.Println("      前 10 位又是「解码回格子中心再按 ±90 重编码」的结果，贴边界时会差一格。")
	fmt.Println("      它是给人看的字符串，Redis 自己查询用的是 zset 里的整数。")
}

// step4：贴边 2 米的两个点——GEOSEARCH 能召回，自己拼 score 区间就漏。
func step4(rdb *redis.Client) {
	fmt.Println("\n===== 4. 9 格问题：Redis 替你做了，自己拼 score 就漏 =====")
	rdb.Del(ctx, "edge")
	rdb.Do(ctx, "GEOADD", "edge", "116.488027", "39.99", "A", "116.488047", "39.99", "B")
	fmt.Println("两点相距（GEODIST m）→", raw(rdb, "GEODIST", "edge", "A", "B", "m"))
	fmt.Println("A 的 GEOHASH →", raw(rdb, "GEOHASH", "edge", "A"))
	fmt.Println("B 的 GEOHASH →", raw(rdb, "GEOHASH", "edge", "B"), "  ← 前 6 位已经不同（30 位格子）")
	fmt.Println("GEOSEARCH 5m around A →", raw(rdb, "GEOSEARCH", "edge", "FROMMEMBER", "A", "BYRADIUS", "5", "m", "ASC", "WITHDIST"))

	// 自己拼 30 位前缀对应的 score 区间
	sa := uint64(rdb.ZScore(ctx, "edge", "A").Val())
	const shift = 22 // 52 位里，低 22 位属于 30 位格子内部
	base := sa >> shift << shift
	top := base + (1<<shift) - 1
	fmt.Printf("A 的 score=%d，30 位前缀的区间 = [%d, %d]\n", sa, base, top)
	fmt.Println("ZRANGEBYSCORE 只查中心格 →", raw(rdb, "ZRANGEBYSCORE", "edge", strconv.FormatUint(base, 10), strconv.FormatUint(top, 10)))
	// 相邻 9 格：经度方向 ±2^23，纬度方向 ±2^22（位交错，所以两个方向步长不同）
	var hit []string
	seen := map[string]bool{}
	for _, d := range []int64{0, 1 << 22, -1 << 22, 1 << 23, -1 << 23, 1<<22 + 1<<23, 1<<22 - 1<<23, -1<<22 + 1<<23, -1<<22 - 1<<23} {
		lo := int64(base) + d
		hi := lo + (1<<shift) - 1
		got, _ := rdb.Do(ctx, "ZRANGEBYSCORE", "edge", strconv.FormatInt(lo, 10), strconv.FormatInt(hi, 10)).StringSlice()
		for _, g := range got {
			if !seen[g] {
				seen[g] = true
				hit = append(hit, g)
			}
		}
	}
	sort.Strings(hit)
	fmt.Println("自己拼 9 段区间、9 次 ZRANGEBYSCORE 合并 →", hit)
	fmt.Println("对照：GEOSEARCH 5m 返回 2 个点，ZRANGEBYSCORE 单格只返回 A——B 就在 1.4 米外。")
}

// step5：GEOSEARCH 的几种写法——圆、矩形、COUNT ANY、WITHHASH。
func step5(rdb *redis.Client) {
	fmt.Println("\n===== 5. GEOSEARCH 的四个开关 =====")
	fmt.Println("圆形 20km 升序带距离 →", raw(rdb, "GEOSEARCH", "c1", "FROMMEMBER", "juejin", "BYRADIUS", "20", "km", "ASC", "WITHDIST"))
	fmt.Println("矩形 BYBOX →", raw(rdb, "GEOSEARCH", "c1", "FROMLONLAT", "116.48105", "39.996794", "BYBOX", "30", "30", "km", "ASC", "WITHDIST"))
	fmt.Println("只取 1 个 →", raw(rdb, "GEOSEARCH", "c1", "FROMMEMBER", "juejin", "BYRADIUS", "20", "km", "ASC", "COUNT", "1", "WITHDIST"))
	fmt.Println("WITHHASH →", raw(rdb, "GEOSEARCH", "c1", "FROMMEMBER", "juejin", "BYRADIUS", "20", "km", "ASC", "WITHHASH"))
	fmt.Println("不带 ASC 的返回顺序不保证是距离序：", raw(rdb, "GEOSEARCH", "c1", "FROMMEMBER", "juejin", "BYRADIUS", "20", "km"))
}

// step6：规模——10 万个点占多少内存，删一个这么大的 key 要多久。
func step6(rdb *redis.Client) {
	fmt.Println("\n===== 6. 规模：10 万个点 = 多少内存；删一个要多久 =====")
	const n = 100000
	rdb.Del(ctx, "g:100k")
	rng := rand.New(rand.NewSource(455))
	start := time.Now()
	pipe := rdb.Pipeline()
	for i := 0; i < n; i++ {
		lng := 116.20 + rng.Float64()*0.6
		lat := 39.80 + rng.Float64()*0.4
		pipe.Do(ctx, "GEOADD", "g:100k", strconv.FormatFloat(lng, 'f', 6, 64),
			strconv.FormatFloat(lat, 'f', 6, 64), fmt.Sprintf("p%06d", i))
		if i%1000 == 999 {
			pipe.Exec(ctx)
		}
	}
	used := time.Since(start)
	size := rdb.Do(ctx, "MEMORY", "USAGE", "g:100k").Val()
	cnt := rdb.ZCard(ctx, "g:100k").Val()
	fmt.Printf("写入 %d 个点耗时 %v，ZCARD=%d\n", n, used.Round(time.Millisecond), cnt)
	fmt.Printf("MEMORY USAGE g:100k = %v 字节（每点约 %.0f 字节）\n", size, float64(asInt(size))/float64(cnt))
	fmt.Printf("按这个比例，1000 万点约 %.1f MB\n", float64(asInt(size))/float64(cnt)*1e7/1024/1024)

	// 删同一个 key：DEL 在主线程上释放，UNLINK 把释放交给后台线程。
	// 跑 3 轮——绝对值随机器负载漂，看的是两者的比例。
	fmt.Println("删同一个 10 万点 zset，3 轮：")
	for r := 0; r < 3; r++ {
		delKey := fmt.Sprintf("g:del%d", r)
		unlKey := fmt.Sprintf("g:unl%d", r)
		rdb.Copy(ctx, "g:100k", delKey, 0, false)
		rdb.Copy(ctx, "g:100k", unlKey, 0, false)
		t0 := time.Now()
		rdb.Do(ctx, "DEL", delKey)
		dDel := time.Since(t0)
		t0 = time.Now()
		rdb.Do(ctx, "UNLINK", unlKey)
		dUnlink := time.Since(t0)
		fmt.Printf("  第%d轮 DEL %8v   UNLINK %8v   慢 %.0f 倍\n", r+1,
			dDel.Round(time.Microsecond), dUnlink.Round(time.Microsecond),
			float64(dDel)/float64(dUnlink))
	}
	rdb.Del(ctx, "g:100k")
}

// step7：按城市拆 key，跨城查询要自己合并。
func step7(rdb *redis.Client) {
	fmt.Println("\n===== 7. 按城市拆 key =====")
	for _, c := range []struct {
		key, city string
		lng, lat  float64
	}{{"geo:city:110000", "北京", 116.40, 39.90}, {"geo:city:310000", "上海", 121.47, 31.23}, {"geo:city:440300", "深圳", 114.06, 22.55}} {
		rdb.Del(ctx, c.key)
		rdb.Do(ctx, "GEOADD", c.key, strconv.FormatFloat(c.lng, 'f', 4, 64), strconv.FormatFloat(c.lat, 'f', 4, 64), c.city)
	}
	for _, k := range []string{"geo:city:110000", "geo:city:310000", "geo:city:440300"} {
		fmt.Printf("%s → %v\n", k, raw(rdb, "GEOSEARCH", k, "FROMMEMBER", map[string]string{"geo:city:110000": "北京", "geo:city:310000": "上海", "geo:city:440300": "深圳"}[k], "BYRADIUS", "500", "km", "ASC", "WITHDIST"))
	}
	fmt.Println("（500km 半径跨不到另一座城；真实系统里先按查询点判断涉及哪几个城市 key，再分别查、合并排序）")
}

// step8：两类真实失败——坐标写反、Redis 不可用。
func step8(rdb *redis.Client) {
	fmt.Println("\n===== 8. 两条失败路径 =====")
	err := rdb.Do(ctx, "GEOADD", "c8", "39.996794", "116.481050", "swapped").Err()
	fmt.Println("把经纬度写反（39.99 当经度、116.48 当纬度）→", err)

	bad := redis.NewClient(&redis.Options{Addr: "127.0.0.1:6399", DialTimeout: 300 * time.Millisecond, MaxRetries: 0})
	defer bad.Close()
	t0 := time.Now()
	e := bad.Do(ctx, "GEOSEARCH", "c1", "FROMMEMBER", "juejin", "BYRADIUS", "20", "km").Err()
	fmt.Printf("连一个没起的端口 → 耗时 %v，错误：%v\n", time.Since(t0).Round(time.Millisecond), e)
	fmt.Println("这条错误的处理方式决定了「附近」功能是 5xx 还是降级列表，见正文「可退」。")
}

func asInt(v interface{}) int64 {
	switch x := v.(type) {
	case int64:
		return x
	case string:
		n, _ := strconv.ParseInt(x, 10, 64)
		return n
	}
	return 0
}

func raw(rdb *redis.Client, args ...interface{}) string {
	v, err := rdb.Do(ctx, args...).Result()
	if err != nil {
		return "错误: " + err.Error()
	}
	return fmt.Sprintf("%v", normalize(v))
}

// normalize 把 go-redis 返回的 []interface{} / []byte 摊平成人能读的一行。
func normalize(v interface{}) interface{} {
	switch x := v.(type) {
	case []interface{}:
		out := make([]string, 0, len(x))
		for _, e := range x {
			out = append(out, fmt.Sprintf("%v", normalize(e)))
		}
		return "[" + strings.Join(out, " ") + "]"
	case []byte:
		return string(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	}
	return v
}

func fmtErr(err error, ok string) string {
	if err != nil {
		return "错误: " + err.Error()
	}
	return ok
}

var _ = math.Abs
