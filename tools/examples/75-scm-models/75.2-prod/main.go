package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// 75.2 生产版：Redis 8.10.2 + Lua 脚本做 ATP 原子预占。
// 与原理版同一组输入：现存量 100、预占 30、安全库存 0、每单 3 件
// → ATP = 100 − 30 − 0 = 70 → 应放行 23 单，余 1 件。

const (
	atpKey   = "stock:75.2:atp:SKU-Z"
	resKey   = "stock:75.2:res:SKU-Z"
	expKey   = "stock:75.2:exp:SKU-Z"
	naiveRes = "stock:75.2:naive:res"
	onHand   = 100
	reserved = 30
	safety   = 0
	perOrder = 3
	baseATP  = onHand - reserved - safety // 70
)

// 四个脚本：预占、释放、支付转实扣、过期回收。
var (
	// 返回 1=预占成功；2=同一订单号已预占（幂等）；0=ATP 不足；-2=ATP key 不存在。
	reserveScript = redis.NewScript(`
if redis.call('HEXISTS', KEYS[2], ARGV[1]) == 1 then return 2 end
local cur = tonumber(redis.call('GET', KEYS[1]) or '-1')
if cur < 0 then return -2 end
local qty = tonumber(ARGV[2])
if cur < qty then return 0 end
redis.call('DECRBY', KEYS[1], qty)
redis.call('HSET', KEYS[2], ARGV[1], qty)
redis.call('ZADD', KEYS[3], ARGV[3], ARGV[1])
return 1
`)
	// 释放预占：只有预占还在才回补；返回 1=释放成功，0=不存在（重复调用不会多加库存）。
	releaseScript = redis.NewScript(`
local qty = redis.call('HGET', KEYS[2], ARGV[1])
if not qty then return 0 end
redis.call('HDEL', KEYS[2], ARGV[1])
redis.call('ZREM', KEYS[3], ARGV[1])
redis.call('INCRBY', KEYS[1], tonumber(qty))
return 1
`)
	// 支付成功：把预占转成实扣（只删预占记录，不回补 ATP）。
	commitScript = redis.NewScript(`
local qty = redis.call('HGET', KEYS[2], ARGV[1])
if not qty then return 0 end
redis.call('HDEL', KEYS[2], ARGV[1])
redis.call('ZREM', KEYS[3], ARGV[1])
return 1
`)
	// 到期回收：把到期时间 <= now 的预占逐条回补 ATP，返回回收的单数。
	expireScript = redis.NewScript(`
local ids = redis.call('ZRANGEBYSCORE', KEYS[3], '-inf', ARGV[1], 'LIMIT', 0, tonumber(ARGV[2]))
local n = 0
for _, id in ipairs(ids) do
  local qty = redis.call('HGET', KEYS[2], id)
  if qty then redis.call('INCRBY', KEYS[1], tonumber(qty)) end
  redis.call('HDEL', KEYS[2], id)
  redis.call('ZREM', KEYS[3], id)
  n = n + 1
end
return n
`)
)

func reserve(ctx context.Context, rdb *redis.Client, order string, qty int, ttl time.Duration) (int64, error) {
	deadline := time.Now().Add(ttl).UnixMilli()
	return reserveScript.Run(ctx, rdb, []string{atpKey, resKey, expKey}, order, qty, deadline).Int64()
}

func release(ctx context.Context, rdb *redis.Client, order string) (int64, error) {
	return releaseScript.Run(ctx, rdb, []string{atpKey, resKey, expKey}, order).Int64()
}

func commit(ctx context.Context, rdb *redis.Client, order string) (int64, error) {
	return commitScript.Run(ctx, rdb, []string{atpKey, resKey, expKey}, order).Int64()
}

func sweepExpired(ctx context.Context, rdb *redis.Client, now time.Time) (int64, error) {
	return expireScript.Run(ctx, rdb, []string{atpKey, resKey, expKey}, now.UnixMilli(), 100).Int64()
}

func reset(ctx context.Context, rdb *redis.Client, atp int) {
	rdb.Del(ctx, atpKey, resKey, expKey)
	rdb.Set(ctx, atpKey, atp, 0)
}

func atpOf(ctx context.Context, rdb *redis.Client) int {
	v, _ := rdb.Get(ctx, atpKey).Int()
	return v
}

// [1] 正常路径：200 个并发请求走 reserve.lua，只有 23 单能拿到库存。
func scenarioNormal(ctx context.Context, rdb *redis.Client) {
	reset(ctx, rdb, baseATP)
	const n = 200
	var mu sync.Mutex
	var ok, rejected int64
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			id := fmt.Sprintf("O-%04d", i+1)
			r, err := reserve(ctx, rdb, id, perOrder, 30*time.Minute)
			if err != nil {
				fmt.Println("  ERR:", err)
				return
			}
			mu.Lock()
			switch r {
			case 1:
				ok++
			case 0:
				rejected++
			}
			mu.Unlock()
		}(i)
	}
	wg.Wait()
	dup, _ := reserve(ctx, rdb, "O-0001", perOrder, 30*time.Minute)
	fmt.Printf("[1] 正常路径（reserve.lua，200 并发 × 每单 3 件）：放行 %d 单，拒绝 %d 单，ATP = %d；重复提交 O-0001 返回码 %d（幂等），ATP 仍为 %d\n",
		ok, rejected, baseATP-int64(ok)*perOrder, dup, atpOf(ctx, rdb))
}

// [2] 失败路径 1：ATP 初始化错用了现存量 100（忘了减预占 30）→ 口径型超卖。
func scenarioRule(ctx context.Context, rdb *redis.Client) {
	reset(ctx, rdb, onHand)
	accepted := 0
	for i := 1; i <= 40; i++ {
		if r, _ := reserve(ctx, rdb, fmt.Sprintf("R-%04d", i), perOrder, 30*time.Minute); r == 1 {
			accepted++
		}
	}
	shippable := baseATP / perOrder
	fmt.Printf("[2] 失败路径 1·口径型超卖（把现存量 100 当 ATP 写入）：40 单放行 %d 单，实际可发 %d 单，多放行 %d 单/%d 件，ATP 余 %d\n",
		accepted, shippable, accepted-shippable, (accepted-shippable)*perOrder, atpOf(ctx, rdb))
}

// [3] 失败路径 2：GET → 判断 → DECRBY 不是原子操作。
// 用屏障把最坏时序摆出来：200 个请求全部读到 70，再各自扣 3。
func scenarioRace(ctx context.Context, rdb *redis.Client) {
	reset(ctx, rdb, baseATP)
	const n = 200
	var wg, readDone sync.WaitGroup
	start := make(chan struct{})
	vals := make([]int, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		readDone.Add(1)
		go func(i int) {
			defer wg.Done()
			v, _ := rdb.Get(ctx, atpKey).Int() // 先查
			vals[i] = v
			readDone.Done()
			<-start // 等 200 个请求都查完
			if vals[i] >= perOrder {
				rdb.DecrBy(ctx, atpKey, perOrder) // 再扣
			}
		}(i)
	}
	readDone.Wait()
	close(start)
	wg.Wait()
	atp := atpOf(ctx, rdb)
	fmt.Printf("[3] 失败路径 2·并发型超卖（GET→判断→DECRBY 非原子，200 个请求都读到 %d 后再扣）：放行 %d 单，ATP = %d − %d×3 = %d，多放行 %d 单（缺口 %d 件）\n",
		baseATP, n, baseATP, n, atp, n-baseATP/perOrder, n*perOrder-baseATP)
	fmt.Printf("    修复：同一批 200 个并发请求改走 reserve.lua → 放行 %d 单、拒绝 %d 单、ATP = %d（数字见 [1]）\n",
		baseATP/perOrder, n-baseATP/perOrder, baseATP%perOrder)
}

// [4] 失败路径 3：预占只靠 key 的 TTL，key 过期消失但 ATP 不会自己回来。
func scenarioExpire(ctx context.Context, rdb *redis.Client) {
	reset(ctx, rdb, baseATP)
	for i := 1; i <= 2; i++ {
		rdb.DecrBy(ctx, atpKey, perOrder)
		rdb.Set(ctx, fmt.Sprintf("%s:E-80%02d", naiveRes, i), perOrder, time.Second)
	}
	before := atpOf(ctx, rdb)
	time.Sleep(1200 * time.Millisecond)
	left, _ := rdb.Exists(ctx, naiveRes+":E-8001", naiveRes+":E-8002").Result()
	after := atpOf(ctx, rdb)
	fmt.Printf("[4] 失败路径 3·预占不回收（只给预占 key 设 1 秒 TTL）：预占 2 单后 ATP = %d；1.2 秒后预占 key 剩 %d 个（已过期消失），ATP 仍 = %d，少卖 2 单/%d 件\n",
		before, left, after, 2*perOrder)

	// 正确做法：预占数量进哈希、到期时间进有序集合，由 expire.lua 按到期时间回补 ATP。
	reset(ctx, rdb, baseATP)
	for i := 1; i <= 2; i++ {
		reserve(ctx, rdb, fmt.Sprintf("E-00%d", i), perOrder, time.Second)
	}
	early, _ := sweepExpired(ctx, rdb, time.Now())
	time.Sleep(1200 * time.Millisecond)
	released, _ := sweepExpired(ctx, rdb, time.Now())
	fmt.Printf("    修复：expire.lua 扫到期有序集合 → 到期前回收 %d 单，1.2 秒后回收 %d 单，ATP 回到 %d\n",
		early, released, atpOf(ctx, rdb))
}

// [5] 可退：取消订单释放（幂等）、支付转实扣、整批 RENAME 回滚。
func scenarioRelease(ctx context.Context, rdb *redis.Client) {
	reset(ctx, rdb, baseATP)
	reserve(ctx, rdb, "O-9001", perOrder, time.Minute)
	afterReserve := atpOf(ctx, rdb)
	rel1, _ := release(ctx, rdb, "O-9001")
	afterRelease := atpOf(ctx, rdb)
	rel2, _ := release(ctx, rdb, "O-9001")
	afterRelease2 := atpOf(ctx, rdb)
	fmt.Printf("[5] 可退·取消订单释放（release.lua）：预占 O-9001 后 ATP = %d；释放 1 次返回 %d → ATP = %d；再释放返回 %d → ATP = %d（幂等，不重复加）\n",
		afterReserve, rel1, afterRelease, rel2, afterRelease2)

	reserve(ctx, rdb, "O-9002", perOrder, time.Second)
	cm, _ := commit(ctx, rdb, "O-9002")
	afterCommit := atpOf(ctx, rdb)
	rel3, _ := release(ctx, rdb, "O-9002")
	time.Sleep(1200 * time.Millisecond)
	released, _ := sweepExpired(ctx, rdb, time.Now())
	fmt.Printf("    已支付转实扣（commit.lua）：返回 %d，ATP = %d；再 release 返回 %d、1.2 秒后 expire 回收 %d 单，ATP 仍 = %d（已实扣不回补）\n",
		cm, afterCommit, rel3, released, atpOf(ctx, rdb))

	rdb.Set(ctx, atpKey+":backup", baseATP, 0)
	rdb.DecrBy(ctx, atpKey, 9)
	bad := atpOf(ctx, rdb)
	rdb.Rename(ctx, atpKey+":backup", atpKey)
	fmt.Printf("    整批回滚：快照 %d → 异常扣掉 9 件 ATP = %d → RENAME 备份恢复 → ATP = %d\n", baseATP, bad, atpOf(ctx, rdb))
}

func scenarioDryRun(ctx context.Context, rdb *redis.Client) {
	atp, err := rdb.Get(ctx, atpKey).Int()
	if err == redis.Nil {
		fmt.Printf("dry-run：ATP key %s 不存在 → 拒绝放行（先初始化 ATP）\n", atpKey)
		return
	}
	fmt.Printf("dry-run：只读 ATP = %d → 可放行 floor(%d/%d) = %d 单（未写 Redis）\n", atp, atp, perOrder, atp/perOrder)
}

func main() {
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "127.0.0.1:16379"
	}
	dryRun := flag.Bool("dry-run", false, "只读检查 ATP 并打印可放行单数，不写 Redis")
	flag.Parse()

	ctx := context.Background()
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	defer rdb.Close()

	info, err := rdb.Info(ctx, "server").Result()
	if err != nil {
		fmt.Fprintln(os.Stderr, "连接 Redis 失败：", err)
		os.Exit(1)
	}
	ver := "unknown"
	for _, line := range strings.Split(info, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "redis_version:") {
			ver = strings.TrimPrefix(line, "redis_version:")
		}
	}
	if *dryRun {
		scenarioDryRun(ctx, rdb)
		return
	}

	fmt.Printf("=== 75.2 生产版：Redis %s ATP 原子预占（SKU-Z 现存量 %d，预占 %d，安全库存 %d → ATP %d，每单 %d 件）===\n",
		ver, onHand, reserved, safety, baseATP, perOrder)
	scenarioNormal(ctx, rdb)
	scenarioRule(ctx, rdb)
	scenarioRace(ctx, rdb)
	scenarioExpire(ctx, rdb)
	scenarioRelease(ctx, rdb)
	fmt.Println("完成：以上每个场景开头都重置了同一条 ATP=70。")
}