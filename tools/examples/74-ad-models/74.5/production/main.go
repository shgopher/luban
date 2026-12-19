// 74.5 生产版：Redis 8.10.2 + Lua 原子脚本做「频控 + 预算」扣减。
// 每个子命令对应正文里的一条「可验」或失败路径：
//
//	go run . atomic    200 个并发请求打同一用户，上限 3 次，原子脚本应恰好放行 3 次
//	go run . race      同一负载换成「先 GET 再 INCR」的非原子写法，看超发
//	go run . budget    100 元预算、15000 次并发请求，对比非原子与原子写法
//	go run . ttl       三种 TTL 写法：-1 永不过期 / 7 秒早退 / 48 小时兜底
//	go run . noscript  SCRIPT FLUSH 之后 EVALSHA 报 NOSCRIPT，回退 EVAL
//	go run . degrade   打开降级开关 fc:degrade，只停频控、不停预算，再恢复
//	go run . timeout   Redis 被暂停（docker pause）时客户端的超时与两种策略
//	go run . holdout   用 FNV-1a 哈希给 100 万个 uid 分 10% 对照组
package main

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	day       = "20261218"
	ttl48h    = 48 * 60 * 60 // 频控/预算 key 的兜底过期秒数：key 自带日期后缀，48 小时只是防泄漏
	cpmCents  = 1            // CPM 10 元 → 每次曝光 0.01 元 = 1 分
	fcKey     = "fc:{c745}:u42:" + day
	budgetKey = "budget:{c745}:" + day
	degradeK  = "fc:degrade"
)

// atomicLua：查频控与扣预算必须在一个脚本里完成，中间不能被别的请求插队。
// 返回码：2 = 放行，1 = 预算不足，0 = 超频。
// KEYS[1] 频控计数；KEYS[2] 当日预算余额（分）；KEYS[3] 降级开关。
// ARGV[1] 频控上限；ARGV[2] 本次花费（分）；ARGV[3] key 兜底过期秒数。
const atomicLua = `
local cap = tonumber(ARGV[1])
local cost = tonumber(ARGV[2])
local ttl = tonumber(ARGV[3])
local degrade = redis.call('EXISTS', KEYS[3])
if degrade == 0 then
  local cnt = tonumber(redis.call('GET', KEYS[1]) or '0')
  if cnt >= cap then return 0 end
end
local left = tonumber(redis.call('GET', KEYS[2]) or '-1')
if left < cost then return 1 end
if degrade == 0 then
  local cnt = redis.call('INCR', KEYS[1])
  if cnt == 1 then redis.call('EXPIRE', KEYS[1], ttl) end
end
redis.call('DECRBY', KEYS[2], cost)
return 2
`

var luaScript = redis.NewScript(atomicLua)

func addr() string {
	if v := os.Getenv("REDIS_ADDR"); v != "" {
		return v
	}
	return "luban745-redis:6379"
}

func newClient(timeout time.Duration) *redis.Client {
	return redis.NewClient(&redis.Options{
		Addr:         addr(),
		DialTimeout:  timeout,
		ReadTimeout:  timeout,
		WriteTimeout: timeout,
		MaxRetries:   0,
	})
}

func must(err error) {
	if err != nil {
		fmt.Println("FATAL:", err)
		os.Exit(1)
	}
}

// setup 写入当天的预算余额与频控上限（上限通过脚本参数传，不单独存 key）。
func setup(ctx context.Context, rdb *redis.Client, budgetCents int64) {
	must(rdb.Del(ctx, fcKey, budgetKey, degradeK).Err())
	must(rdb.Set(ctx, budgetKey, budgetCents, 48*time.Hour).Err())
}

// attempt 走生产路径：go-redis 的 Script.Run 先 EVALSHA，遇到 NOSCRIPT 自动回退 EVAL。
func attempt(ctx context.Context, rdb *redis.Client, cap int) (int64, error) {
	keys := []string{fcKey, budgetKey, degradeK}
	r, err := luaScript.Run(ctx, rdb, keys, cap, cpmCents, ttl48h).Int64()
	return r, err
}

func codeName(r int64) string {
	switch r {
	case 2:
		return "放行"
	case 1:
		return "预算不足"
	case 0:
		return "超频"
	}
	return "未知"
}

// cmdRace：非原子写法「先 GET 计数，业务处理 2ms，再 INCR」。
// 8 批 × 25 个并发请求，模拟同一用户在同一时刻被多个广告位同时请求。
func cmdRace(ctx context.Context, rdb *redis.Client, cap int) {
	const rounds, perRound = 8, 25
	setup(ctx, rdb, 100000)
	var passed int64
	for r := 0; r < rounds; r++ {
		var ready, done sync.WaitGroup
		gate := make(chan struct{})
		for i := 0; i < perRound; i++ {
			ready.Add(1)
			done.Add(1)
			go func() {
				defer done.Done()
				ready.Done()
				<-gate
				cur, err := rdb.Get(ctx, fcKey).Int()
				if err != nil && !errors.Is(err, redis.Nil) {
					return
				}
				if cur >= cap {
					return
				}
				time.Sleep(2 * time.Millisecond) // 业务处理：查库存、竞价、渲染
				rdb.Incr(ctx, fcKey)
				rdb.DecrBy(ctx, budgetKey, cpmCents)
				atomic.AddInt64(&passed, 1)
			}()
		}
		ready.Wait()
		close(gate)
		done.Wait()
	}
	cnt, _ := rdb.Get(ctx, fcKey).Int()
	left, _ := rdb.Get(ctx, budgetKey).Int()
	fmt.Printf("非原子 GET→(2ms 业务)→INCR：%d 批 × %d 并发，上限 %d 次\n", rounds, perRound, cap)
	fmt.Printf("放行 %d 次（应≤%d，超发 %d 次）；频控计数=%d；预算余额=%d 分\n",
		passed, cap, int64(passed)-int64(cap), cnt, left)
}

// cmdAtomic：同一批负载走 Lua 原子脚本。
func cmdAtomic(ctx context.Context, rdb *redis.Client, cap int) {
	const rounds, perRound = 8, 25
	setup(ctx, rdb, 100000)
	var pass, overFreq, noBudget, other int64
	for r := 0; r < rounds; r++ {
		var ready, done sync.WaitGroup
		gate := make(chan struct{})
		for i := 0; i < perRound; i++ {
			ready.Add(1)
			done.Add(1)
			go func() {
				defer done.Done()
				ready.Done()
				<-gate
				code, err := attempt(ctx, rdb, cap)
				if err != nil {
					atomic.AddInt64(&other, 1)
					return
				}
				switch code {
				case 2:
					atomic.AddInt64(&pass, 1)
				case 1:
					atomic.AddInt64(&noBudget, 1)
				case 0:
					atomic.AddInt64(&overFreq, 1)
				}
			}()
		}
		ready.Wait()
		close(gate)
		done.Wait()
	}
	cnt, _ := rdb.Get(ctx, fcKey).Int()
	left, _ := rdb.Get(ctx, budgetKey).Int()
	ttl, _ := rdb.TTL(ctx, fcKey).Result()
	fmt.Printf("Lua 原子脚本（EVALSHA）：%d 批 × %d 并发，上限 %d 次\n", rounds, perRound, cap)
	fmt.Printf("放行 %d；超频拒绝 %d；预算不足 %d；异常 %d\n", pass, overFreq, noBudget, other)
	fmt.Printf("频控计数=%d；预算余额=%d 分；频控 key TTL=%s\n", cnt, left, ttl.Round(time.Second))
}

// cmdBudget：100 元预算 = 10000 分，每次曝光 1 分，15000 次并发请求。
func cmdBudget(ctx context.Context, rdb *redis.Client, atomicMode bool) {
	const budgetCents, cost, total = 10000, 1, 15000
	const workers = 100
	if atomicMode {
		setup(ctx, rdb, budgetCents)
	} else {
		setup(ctx, rdb, budgetCents)
	}
	jobs := make(chan struct{}, workers)
	var pass, rejected, other int64
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range jobs {
				if atomicMode {
					code, err := attempt(ctx, rdb, 100000000) // 频控上限调大，只观察预算
					if err != nil {
						atomic.AddInt64(&other, 1)
						continue
					}
					switch code {
					case 2:
						atomic.AddInt64(&pass, 1)
					case 1:
						atomic.AddInt64(&rejected, 1)
					}
				} else {
					cur, err := rdb.Get(ctx, budgetKey).Int()
					if err != nil && !errors.Is(err, redis.Nil) {
						continue
					}
					if cur < cost {
						atomic.AddInt64(&rejected, 1)
						continue
					}
					time.Sleep(time.Millisecond) // 先查余额，业务处理后再扣
					if err := rdb.DecrBy(ctx, budgetKey, cost).Err(); err != nil {
						continue
					}
					atomic.AddInt64(&pass, 1)
				}
			}
		}()
	}
	for i := 0; i < total; i++ {
		jobs <- struct{}{}
	}
	close(jobs)
	wg.Wait()
	left, _ := rdb.Get(ctx, budgetKey).Int()
	name := "非原子 GET→(1ms)→DECRBY"
	if atomicMode {
		name = "Lua 原子脚本"
	}
	fmt.Printf("%s：预算 %d 分（100 元）、每次 %d 分、%d 次请求（%d 并发）\n", name, budgetCents, cost, total, workers)
	fmt.Printf("放行 %d；预算不足拒绝 %d；异常 %d；预算余额 %d 分（超支 %d 分）\n",
		pass, rejected, other, left, -left)
}

// cmdTTL：三种容易写错的 TTL。
func cmdTTL(ctx context.Context, rdb *redis.Client) {
	k1 := "fc:{c745}:ttl-nokey:" + day
	k2 := "fc:{c745}:ttl-unit:" + day
	k3 := "fc:{c745}:ttl-ok:" + day
	must(rdb.Del(ctx, k1, k2, k3).Err())
	rdb.Set(ctx, k1, 0, 0)
	rdb.Incr(ctx, k1)
	t1, _ := rdb.TTL(ctx, k1).Result()
	sec := func(d time.Duration) string {
		if d < 0 {
			return "-1（没有过期时间）"
		}
		return fmt.Sprintf("%d 秒", int64(d.Seconds()))
	}
	fmt.Printf("写法 A 只 INCR 不设过期：TTL=%s → 永远不过期，第二天同一批用户继续被限\n", sec(t1))

	rdb.Set(ctx, k2, 0, 0)
	rdb.Incr(ctx, k2)
	rdb.Expire(ctx, k2, 7*time.Second) // 想要 7 天，实际单位是秒
	t2, _ := rdb.TTL(ctx, k2).Result()
	fmt.Printf("写法 B EXPIRE 7（以为 7 天）：TTL=%s；", sec(t2))
	time.Sleep(8 * time.Second)
	exists, _ := rdb.Exists(ctx, k2).Result()
	fmt.Printf("8 秒后 key 存在=%d → 频控归零，上限形同虚设\n", exists)

	rdb.Set(ctx, k3, 0, 0)
	rdb.Incr(ctx, k3)
	rdb.Expire(ctx, k3, 48*time.Hour)
	t3, _ := rdb.TTL(ctx, k3).Result()
	fmt.Printf("写法 C 日期后缀 + EXPIRE %d（48 小时兜底）：TTL=%s\n", ttl48h, sec(t3))
}

// cmdNoscript：SCRIPT FLUSH 后手写 EVALSHA 会撞 NOSCRIPT；生产代码必须回退 EVAL。
func cmdNoscript(ctx context.Context, rdb *redis.Client) {
	setup(ctx, rdb, 100000)
	sha, err := rdb.ScriptLoad(ctx, atomicLua).Result()
	must(err)
	fmt.Printf("SCRIPT LOAD → sha1=%s…\n", sha[:12])
	keys := []string{fcKey, budgetKey, degradeK}
	r, err := rdb.EvalSha(ctx, sha, keys, 3, cpmCents, ttl48h).Int64()
	fmt.Printf("第一次 EVALSHA：code=%d（%s） err=%v\n", r, codeName(r), err)

	must(rdb.ScriptFlush(ctx).Err())
	fmt.Println("执行 SCRIPT FLUSH（模拟 Redis 重启 / 主从切换后脚本缓存丢失）")
	r, err = rdb.EvalSha(ctx, sha, keys, 3, cpmCents, ttl48h).Int64()
	fmt.Printf("再次 EVALSHA：err=%v\n", err)
	r, err = rdb.Eval(ctx, atomicLua, keys, 3, cpmCents, ttl48h).Int64()
	fmt.Printf("回退 EVAL：code=%d（%s） err=%v\n", r, codeName(r), err)
}

// cmdDegrade：降级开关只停频控，预算检查照旧。
func cmdDegrade(ctx context.Context, rdb *redis.Client) {
	cap := 3
	setup(ctx, rdb, 100000)
	seq := func(label string, n int) {
		fmt.Printf("%s：", label)
		for i := 0; i < n; i++ {
			c, err := attempt(ctx, rdb, cap)
			if err != nil {
				fmt.Printf(" ERR(%v)", err)
				continue
			}
			fmt.Printf("%d(%s) ", c, codeName(c))
		}
		fmt.Println()
	}
	seq("正常：连发 3 次", 3)
	must(rdb.Set(ctx, degradeK, "1", 0).Err())
	seq("SET fc:degrade 1 后连发 2 次", 2)
	must(rdb.Del(ctx, degradeK).Err())
	seq("DEL fc:degrade 后发 1 次", 1)
	cnt, _ := rdb.Get(ctx, fcKey).Int()
	left, _ := rdb.Get(ctx, budgetKey).Int()
	fmt.Printf("结束时频控计数=%d（降级期间没涨）；预算余额=%d 分（降级期间照样扣钱）\n", cnt, left)
}

// cmdTimeout：Redis 被 docker pause 时，客户端 200ms 超时；两种策略各自的结果只打印，不落库。
func cmdTimeout(ctx context.Context, rdb *redis.Client) {
	start := time.Now()
	_, err := attempt(ctx, rdb, 3)
	fmt.Printf("Redis 暂停时调用：耗时 %s，err=%v\n", time.Since(start).Round(time.Millisecond), err)
	if err != nil {
		fmt.Println("fail-open  （放行并打降级日志）：可能超频，但流量不丢")
		fmt.Println("fail-closed（拒绝并返回空广告）：不超频，但这一段流量白丢")
	}
}

// cmdHoldout：FNV-1a(uid + 盐) % 100 < 10 → 对照组；同一 uid 永远分到同一组，改盐=重新洗牌。
func cmdHoldout(_ context.Context, _ *redis.Client) {
	const n = 1_000_000
	salt := "exp-745-01"
	control := 0
	for i := 0; i < n; i++ {
		if isControl(fmt.Sprintf("u%d", i), salt) {
			control++
		}
	}
	fmt.Printf("holdout 分流：%d 个 uid，盐=%s，mod 100 < 10 → 对照组 %d（%.2f%%），实验组 %d\n",
		n, salt, control, float64(control)/n*100, n-control)
	fmt.Printf("u5：盐 %s → 对照组=%v（实验组）；换盐 exp-745-02 → 对照组=%v（改盐=重新洗牌）\n",
		salt, isControl("u5", salt), isControl("u5", "exp-745-02"))
}

func isControl(uid, salt string) bool {
	h := fnv.New32a()
	_, _ = h.Write([]byte(uid + ":" + salt))
	return h.Sum32()%100 < 10
}

func main() {
	cmd := "atomic"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	ctx := context.Background()
	timeout := 200 * time.Millisecond
	if cmd == "timeout" {
		rdb := newClient(200 * time.Millisecond)
		defer rdb.Close()
		cmdTimeout(ctx, rdb)
		return
	}
	rdb := newClient(timeout)
	defer rdb.Close()
	switch cmd {
	case "race":
		cmdRace(ctx, rdb, 3)
	case "atomic":
		cmdAtomic(ctx, rdb, 3)
	case "budget":
		cmdBudget(ctx, rdb, false)
		cmdBudget(ctx, rdb, true)
	case "ttl":
		cmdTTL(ctx, rdb)
	case "noscript":
		cmdNoscript(ctx, rdb)
	case "degrade":
		cmdDegrade(ctx, rdb)
	case "holdout":
		cmdHoldout(ctx, rdb)
	default:
		fmt.Println("unknown command:", cmd)
		os.Exit(2)
	}
}