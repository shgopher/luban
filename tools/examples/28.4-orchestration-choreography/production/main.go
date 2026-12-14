// 28.4 生产版：真 Redis 7.4.1 上跑业务工作流的两个机制——
//   (1) durable timer：定时器写进 Redis ZSET，进程重启后仍能触发；
//   (2) 在途实例版本钉住：流程定义升级后，v1 在途实例仍按 v1 跑完。
// 用逻辑时刻（整数 t）代替真实时间戳，让回显跨机器逐字可复现。
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/redis/go-redis/v9"
)

// 流程定义按版本存；v2 在「扣款」前插入一个人工审批节点。
var flowDefs = map[int][]string{
	1: {"预留库存", "扣款", "发货"},
	2: {"预留库存", "主管审批", "扣款", "发货"},
}

const timerKey = "284:timers" // 持久化定时器集合（ZSET）

func newClient(addr string) *redis.Client {
	return redis.NewClient(&redis.Options{Addr: addr, DialTimeout: 2 * time.Second, ReadTimeout: 5 * time.Second})
}

// 进程 1：写流程状态和定时器后退出；进程 2：重启后从 Redis 恢复并触发。
func runTimer(ctx context.Context, c *redis.Client) {
	flowKey := "284:flow:wf1"
	fmt.Println("--- 进程 1：写定时器后退出 ---")
	if err := c.HSet(ctx, flowKey, "version", 2, "step", 2, "status", "waiting_approval").Err(); err != nil {
		panic(err)
	}
	fmt.Println("  写流程状态 flow:284-wf1 = version=2 step=2 status=waiting_approval")
	c.ZAdd(ctx, timerKey,
		redis.Z{Score: 3, Member: "284-wf1:审批到期"},  // t=3 到期
		redis.Z{Score: 9, Member: "284-wf1:发货超时"},  // t=9 才到期
	)
	fmt.Println("  ZADD 284:timers 3 审批到期 / 9 发货超时（逻辑时刻 t）")
	fmt.Println("  进程 1 退出：内存里的 time.After 随之消失")

	fmt.Println("--- 进程 2：重启后只认 Redis 里的定时器 ---")
	ver, _ := c.HGet(ctx, flowKey, "version").Result()
	status, _ := c.HGet(ctx, flowKey, "status").Result()
	fmt.Printf("  从 Redis 读回 flow:284-wf1 = version=%s status=%s\n", ver, status)

	// 新建 client 模拟一个全新进程；定时器不在内存，全在 Redis。
	c2 := newClient(c.Options().Addr)
	defer c2.Close()
	due, err := c2.ZRangeByScore(ctx, timerKey, &redis.ZRangeBy{Min: "-inf", Max: "3"}).Result()
	if err != nil {
		panic(err)
	}
	fmt.Printf("  ZRANGEBYSCORE 284:timers -inf 3 → 命中 %d 条：%v\n", len(due), due)
	fmt.Println("  （发货超时 score=9 未到期，不命中）")
	for _, member := range due {
		c2.HSet(ctx, flowKey, "status", "escalated")
		fmt.Printf("  触发 %s → 状态改为 escalated（转人工升级，不是 failed）\n", member)
	}
	final, _ := c2.HGet(ctx, flowKey, "status").Result()
	fmt.Printf("  再读 status=%s：重启后定时器确实触发了\n", final)
}

// 在途实例 A 钉住 v1；流程定义升级到 v2 后，A 按 v1 走，新实例 B 按 v2 走。
func runVersion(ctx context.Context, c *redis.Client) {
	c.HSet(ctx, "284:flow:A", "version", 1, "step", 1)
	fmt.Println("--- 在途实例版本钉住 ---")
	fmt.Println("  HSET flow:284-A = version=1 step=1（v1 启动，已完成「预留库存」）")
	fmt.Printf("  流程定义升级：v1=%v → v2=%v\n", flowDefs[1], flowDefs[2])

	vA, _ := c.HGet(ctx, "284:flow:A", "version").Result()
	sA, _ := c.HGet(ctx, "284:flow:A", "step").Result()
	var ia, sa int
	fmt.Sscanf(vA, "%d", &ia)
	fmt.Sscanf(sA, "%d", &sa)
	fmt.Printf("  实例 A 读到 version=%s → 下一步=%s（钉住旧版，不被插入审批）\n", vA, flowDefs[ia][sa])

	c.HSet(ctx, "284:flow:B", "version", 2, "step", 1)
	vB, _ := c.HGet(ctx, "284:flow:B", "version").Result()
	var ib int
	fmt.Sscanf(vB, "%d", &ib)
	fmt.Printf("  新实例 B 读到 version=%s → 下一步=%s（走新版）\n", vB, flowDefs[ib][1])
}

// 失败路径：在途实例的 version 在流程定义里找不到。
func runFailVersion(ctx context.Context, c *redis.Client) {
	c.HSet(ctx, "284:flow:bad", "version", 99, "step", 1)
	v, _ := c.HGet(ctx, "284:flow:bad", "version").Result()
	var iv int
	fmt.Sscanf(v, "%d", &iv)
	if _, ok := flowDefs[iv]; !ok {
		fmt.Fprintf(os.Stderr, "未知流程版本 v=%s：定义里只有 %v（缺什么条件：该版本的流程定义没注册）\n", v, []int{1, 2})
		os.Exit(3)
	}
}

func main() {
	addr := flag.String("addr", "127.0.0.1:56384", "Redis 地址")
	caseName := flag.String("case", "timer", "timer | version | dry-run | fail-version")
	flag.Parse()

	if *caseName == "dry-run" {
		fmt.Println("dry-run：只打印计划，不连 Redis、不写任何键（可退）")
		fmt.Println("  计划 ZADD 284:timers 3 审批到期")
		fmt.Println("  计划 HSET 284:flow:wf1 status=waiting_approval")
		fmt.Println("  实际写入 0 个键")
		return
	}

	c := newClient(*addr)
	ctx := context.Background()
	if err := c.Ping(ctx).Err(); err != nil {
		fmt.Fprintf(os.Stderr, "连接 Redis 失败：%v（缺什么条件：%s 上没有 Redis 7.4.1）\n", err, *addr)
		os.Exit(1)
	}
	defer c.Close()

	switch *caseName {
	case "timer":
		runTimer(ctx, c)
	case "version":
		runVersion(ctx, c)
	case "fail-version":
		runFailVersion(ctx, c)
	default:
		fmt.Fprintln(os.Stderr, "case 只能是 timer | version | dry-run | fail-version")
		os.Exit(2)
	}
}
