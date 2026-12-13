// 31.2 生产版：Redis 7.4.1 Streams，两条消费组、重投去重与死信。
// -dry 不写业务状态、不 ACK；所有写入都限定在 -prefix 指定的键。
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

type Event struct {
	ID      string
	Type    string
	OrderID string
	Amount  string
	TraceID string
}

func main() {
	addr := flag.String("addr", "127.0.0.1:56382", "Redis 地址")
	prefix := flag.String("prefix", "luban312:v1", "键前缀")
	group := flag.String("group", "coupon", "消费组")
	consumer := flag.String("consumer", "c-1", "消费者名")
	replay := flag.Bool("replay", false, "从 PEL 重读 pending 事件")
	dry := flag.Bool("dry", false, "只列计划，不写状态、不 ACK")
	crashID := flag.String("crash-id", "", "模拟在该事件 ACK 前退出")
	flag.Parse()
	cmd := flag.Arg(0)
	if cmd == "" {
		fmt.Fprintln(os.Stderr, "用法：prod init|addgroup|produce|consume|rewind|pending|stats|fail-nogroup")
		os.Exit(2)
	}
	rdb := redis.NewClient(&redis.Options{Addr: *addr, DialTimeout: 2 * time.Second})
	ctx := context.Background()
	stream := *prefix + ":orders"
	seen := *prefix + ":seen:" + *group
	effects := *prefix + ":effects"
	dlq := *prefix + ":dlq:" + *group

	var err error
	switch cmd {
	case "init", "addgroup":
		err = rdb.XGroupCreateMkStream(ctx, stream, *group, "0").Err()
		if err != nil && err.Error() != "BUSYGROUP Consumer Group name already exists" {
			fail(err)
		}
		fmt.Printf("XGROUP CREATE %s %s 0 MKSTREAM：新消费组从历史事件起点开始，生产者不改\n", stream, *group)
	case "produce":
		events := []Event{
			{"e-1001", "OrderPaid", "o-1", "88", "t-1001"},
			{"e-1002", "OrderPaid", "o-2", "25", "t-1002"},
			{"e-1001", "OrderPaid", "o-1", "88", "t-1001"},
			{"e-1003", "OrderPaid", "o-9", "bad", "t-1003"},
		}
		for i, e := range events {
			id := fmt.Sprintf("%d-0", i+1)
			err = rdb.XAdd(ctx, &redis.XAddArgs{Stream: stream, ID: id, Values: map[string]interface{}{
				"event_id": e.ID, "type": e.Type, "order_id": e.OrderID, "amount": e.Amount, "trace_id": e.TraceID,
			}}).Err()
			if err != nil {
				fail(err)
			}
			fmt.Printf("XADD %s：%s %s order=%s amount=%s trace=%s\n", id, e.ID, e.Type, e.OrderID, e.Amount, e.TraceID)
		}
	case "consume":
		start := ">"
		if *replay {
			start = "0"
		}
		streams, err2 := rdb.XReadGroup(ctx, &redis.XReadGroupArgs{
			Group: *group, Consumer: *consumer, Streams: []string{stream, start}, Count: 10, Block: -1, NoAck: *dry,
		}).Result()
		if err2 != nil {
			fail(err2)
		}
		n := 0
		for _, s := range streams {
			for _, m := range s.Messages {
				n++
				e := Event{ID: str(m.Values, "event_id"), Type: str(m.Values, "type"), OrderID: str(m.Values, "order_id"), Amount: str(m.Values, "amount"), TraceID: str(m.Values, "trace_id")}
				if *dry {
					fmt.Printf("dry：%s %s 将归档到 %s；不写状态、不 ACK\n", m.ID, e.ID, effects)
					continue
				}
				if _, convErr := strconv.Atoi(e.Amount); convErr != nil {
					id, xerr := rdb.XAdd(ctx, &redis.XAddArgs{Stream: dlq, Values: map[string]interface{}{
						"reason": "invalid amount", "event_id": e.ID, "stream_id": m.ID, "trace_id": e.TraceID,
					}}).Result()
					if xerr != nil {
						fail(xerr)
					}
					rdb.XAck(ctx, stream, *group, m.ID)
					fmt.Printf("毒事件 %s amount=%q → XADD %s %s；XACK %s\n", e.ID, e.Amount, dlq, id, m.ID)
					continue
				}
				// Lua 在 Redis 内原子执行：SADD 成功才 HINCRBY，避免「标记成功、副作用没做」。
				added, evalErr := rdb.Eval(ctx, `
if redis.call("SADD", KEYS[1], ARGV[1]) == 1 then
  redis.call("HINCRBY", KEYS[2], ARGV[2], 1)
  return 1
end
return 0`, []string{seen, effects}, e.ID, *group).Int()
				if evalErr != nil {
					fail(evalErr)
				}
				if added == 1 {
					fmt.Printf("新事件 %s trace=%s：Lua 原子执行 SADD+HINCRBY；副作用 %s=+1\n", e.ID, e.TraceID, *group)
				} else {
					fmt.Printf("重投 %s：SADD=0，Lua 不增加副作用；跳过重复扣减\n", e.ID)
				}
				if *crashID != "" && e.ID == *crashID {
					fmt.Printf("模拟进程在 XACK 前退出：%s 留在 PEL\n", m.ID)
					continue
				}
				rdb.XAck(ctx, stream, *group, m.ID)
				fmt.Printf("XACK %s → 1\n", m.ID)
			}
		}
		if n == 0 {
			fmt.Println("XREADGROUP：本次没有读到事件")
		}
	case "rewind":
		err = rdb.XGroupSetID(ctx, stream, *group, "0").Err()
		if err != nil {
			fail(err)
		}
		fmt.Printf("XGROUP SETID %s %s 0：位点退回起点；幂等集合保持不变\n", stream, *group)
	case "pending":
		sum, err2 := rdb.XPending(ctx, stream, *group).Result()
		if err2 != nil {
			fail(err2)
		}
		fmt.Printf("XPENDING：pending=%d 消费者=%d\n", sum.Count, len(sum.Consumers))
		for name, n := range sum.Consumers {
			fmt.Printf("  %s pending=%d\n", name, n)
		}
	case "stats":
		nCoupon, err2 := rdb.SCard(ctx, *prefix+":seen:coupon").Result()
		if err2 != nil {
			fail(err2)
		}
		nAudit, err2 := rdb.SCard(ctx, *prefix+":seen:audit").Result()
		if err2 != nil {
			fail(err2)
		}
		m, err2 := rdb.HGetAll(ctx, effects).Result()
		if err2 != nil {
			fail(err2)
		}
		dlCoupon, err2 := rdb.XLen(ctx, *prefix+":dlq:coupon").Result()
		if err2 != nil {
			fail(err2)
		}
		dlAudit, err2 := rdb.XLen(ctx, *prefix+":dlq:audit").Result()
		if err2 != nil {
			fail(err2)
		}
		fmt.Printf("去重集合 coupon=%d audit=%d；副作用 coupon=%s audit=%s；死信 coupon=%d audit=%d\n",
			nCoupon, nAudit, m["coupon"], m["audit"], dlCoupon, dlAudit)
	case "fail-nogroup":
		_, err2 := rdb.XReadGroup(ctx, &redis.XReadGroupArgs{
			Group: "missing-group", Consumer: "c-1", Streams: []string{stream, ">"}, Count: 1, Block: -1,
		}).Result()
		if err2 == nil {
			fmt.Println("未复现失败：missing-group 竟然存在")
			return
		}
		fmt.Println("XREADGROUP missing-group → " + err2.Error())
	default:
		fmt.Fprintln(os.Stderr, "未知命令："+cmd)
		os.Exit(2)
	}
	if err != nil {
		fail(err)
	}
}

func str(m map[string]interface{}, k string) string {
	if v, ok := m[k]; ok {
		if s, ok := v.(string); ok {
			return s
		}
		return fmt.Sprint(v)
	}
	return ""
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "ERROR：", err)
	os.Exit(1)
}
