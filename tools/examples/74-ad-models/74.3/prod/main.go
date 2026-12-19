package main

import (
	"context"
	_ "embed"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

//go:embed deduct.lua
var deductLua string

const (
	budgetKey = "ad:budget:7"        // 计划 7 的剩余预算（单位：分）
	eventsKey = "ad:budget:7:events" // 已计费的 click_id 集合，用于幂等
	budget    = 10000               // 100.00 元
	cost      = 300                 // 3.00 元/次点击
	workers   = 50
)

var (
	ctx      = context.Background()
	deduct   = redis.NewScript(deductLua)
	mu       sync.Mutex
)

func reset(rdb *redis.Client) {
	rdb.Del(ctx, budgetKey, eventsKey)
	rdb.Set(ctx, budgetKey, budget, 0)
}

// 错误做法：先读余额、再扣减，两条命令之间别的请求可以插进来。
func nonAtomicCharge(rdb *redis.Client, n int) (passed int, left int64) {
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			v, _ := rdb.Get(ctx, budgetKey).Int64()
			time.Sleep(10 * time.Millisecond) // 模拟校验、算折扣等业务处理
			if v >= cost {
				rdb.DecrBy(ctx, budgetKey, cost)
				mu.Lock()
				passed++
				mu.Unlock()
			}
		}()
	}
	close(start)
	wg.Wait()
	left, _ = rdb.Get(ctx, budgetKey).Int64()
	return passed, left
}

// 生产做法：整段判断与扣减交给 Redis 上的 Lua 脚本一次执行。
func charge(rdb *redis.Client, clickID string, dry bool) int64 {
	dryFlag := "0"
	if dry {
		dryFlag = "1"
	}
	code, err := deduct.Run(ctx, rdb, []string{budgetKey, eventsKey}, cost, clickID, dryFlag).Int64()
	if err != nil {
		fmt.Println("EVAL 失败：", err)
		os.Exit(1)
	}
	return code
}

func concurrentCharge(rdb *redis.Client, n int) map[int64]int {
	var wg sync.WaitGroup
	start := make(chan struct{})
	counts := map[int64]int{}
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			code := charge(rdb, fmt.Sprintf("click-%03d", i), false)
			mu.Lock()
			counts[code]++
			mu.Unlock()
		}(i)
	}
	close(start)
	wg.Wait()
	return counts
}

func main() {
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "127.0.0.1:56379"
	}
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	if err := rdb.Ping(ctx).Err(); err != nil {
		fmt.Println("redis 不可用，拒绝启动：", err)
		os.Exit(1)
	}
	defer rdb.Close()

	if os.Getenv("DRY_RUN") == "1" {
		reset(rdb)
		fmt.Println("=== DRY_RUN=1：只判定不扣款 ===")
		for i := 1; i <= 5; i++ {
			code := charge(rdb, fmt.Sprintf("dry-%03d", i), true)
			fmt.Printf("dry-%03d → 返回 %d（3=可扣，4=会拒绝）\n", i, code)
		}
		left, _ := rdb.Get(ctx, budgetKey).Int64()
		fmt.Printf("余额仍为 %d 分（%.2f 元）\n", left, float64(left)/100)
		return
	}

	fmt.Printf("参数：预算 %d 分（100.00 元），单次点击 %d 分（3.00 元），理论上限 %d 笔\n\n",
		budget, cost, budget/cost)

	reset(rdb)
	ok, left := nonAtomicCharge(rdb, workers)
	fmt.Println("=== 失败路径 1：先查余额再扣减（非原子）===")
	fmt.Printf("%d 个并发点击：放行 %d 笔，余额 %d 分（%.2f 元）\n\n",
		workers, ok, left, float64(left)/100)

	reset(rdb)
	fmt.Println("=== 失败路径 2：同一 click_id 重报两次（没有幂等）===")
	rdb.DecrBy(ctx, budgetKey, cost)
	rdb.DecrBy(ctx, budgetKey, cost)
	left, _ = rdb.Get(ctx, budgetKey).Int64()
	fmt.Printf("click-001 连扣两次，余额 %d 分（%.2f 元）\n\n", left, float64(left)/100)

	reset(rdb)
	fmt.Println("=== 生产做法：Lua 原子扣减 + click_id 幂等 ===")
	c1 := charge(rdb, "click-001", false)
	c2 := charge(rdb, "click-001", false)
	left, _ = rdb.Get(ctx, budgetKey).Int64()
	fmt.Printf("click-001 第一次返回 %d、第二次返回 %d（2=重复），余额 %d 分\n", c1, c2, left)

	reset(rdb)
	counts := concurrentCharge(rdb, workers)
	left, _ = rdb.Get(ctx, budgetKey).Int64()
	fmt.Printf("%d 个并发不同 click_id：成功 %d 笔，预算不足 %d 笔，余额 %d 分（%.2f 元）\n",
		workers, counts[1], counts[0], left, float64(left)/100)
}