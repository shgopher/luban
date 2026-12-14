package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	stream = "luban282:in"  // 主流：只追加，不删改历史
	dlq    = "luban282:dlq" // 死信流：处理不了的消息隔离在这里
	group  = "luban282:g1"  // 消费组：同一条消息只投给组内一个消费者
)

type envelope struct{ typ, body string }

// mapOrder 与原理版逐字相同：格式转换留在 Go 代码里，能单测、能进版本库。
func mapOrder(body string) (int64, int64, error) {
	var id, cents int64
	for _, kv := range strings.Split(body, ";") {
		p := strings.SplitN(kv, "=", 2)
		if len(p) != 2 {
			return 0, 0, fmt.Errorf("字段没有等号: %q", kv)
		}
		switch p[0] {
		case "order_id":
			n, err := strconv.ParseInt(p[1], 10, 64)
			if err != nil {
				return 0, 0, fmt.Errorf("order_id 不是整数: %q", p[1])
			}
			id = n
		case "amt":
			f, err := strconv.ParseFloat(p[1], 64)
			if err != nil {
				return 0, 0, fmt.Errorf("amt 不是数字: %q", p[1])
			}
			cents = int64(f * 100)
		}
	}
	return id, cents, nil
}

func seed(ctx context.Context, rdb *redis.Client) {
	// 每次运行追加 4 条新消息：不删旧数据，实验可反复跑。
	for _, m := range []envelope{
		{"ORDER_CREATE", "order_id=1001;amt=1299"},
		{"REFUND", "order_id=1002;amt=499"},
		{"UNKNOWN", "order_id=1003;amt=1"},
		{"ORDER_CREATE", "order_id=1004;amt=abc"},
	} {
		if err := rdb.XAdd(ctx, &redis.XAddArgs{
			Stream: stream,
			Values: map[string]interface{}{"type": m.typ, "body": m.body},
		}).Err(); err != nil {
			fmt.Fprintf(os.Stderr, "投递失败：%v\n", err)
			os.Exit(3)
		}
	}
}

func replay(ctx context.Context, rdb *redis.Client) {
	msgs, err := rdb.XRange(ctx, dlq, "-", "+").Result()
	if err != nil {
		fmt.Fprintf(os.Stderr, "读取死信失败：%v\n", err)
		os.Exit(3)
	}
	if len(msgs) == 0 {
		fmt.Println("死信流为空，无需重放")
		return
	}
	for _, m := range msgs {
		typ := fmt.Sprint(m.Values["type"])
		body := fmt.Sprint(m.Values["body"])
		// 真实修复动作要由业务方确认；这里只演示「改完再投」这条路。
		if typ == "UNKNOWN" {
			typ = "ORDER_CREATE"
		}
		body = strings.ReplaceAll(body, "amt=abc", "amt=1299")
		if err := rdb.XAdd(ctx, &redis.XAddArgs{
			Stream: stream,
			Values: map[string]interface{}{"type": typ, "body": body, "replayed_from": m.ID},
		}).Err(); err != nil {
			fmt.Fprintf(os.Stderr, "重投失败：%v\n", err)
			os.Exit(3)
		}
		fmt.Printf("REPLAY %s -> %s type=%s body=%s\n", m.ID, stream, typ, body)
	}
}

func consume(ctx context.Context, rdb *redis.Client, dry bool) {
	if err := rdb.XGroupCreateMkStream(ctx, stream, group, "0").Err(); err != nil &&
		!strings.Contains(err.Error(), "BUSYGROUP") {
		fmt.Fprintf(os.Stderr, "建消费组失败：%v\n", err)
		os.Exit(3)
	}
	streams, err := rdb.XReadGroup(ctx, &redis.XReadGroupArgs{
		Group: group, Consumer: "c1", Streams: []string{stream, ">"}, Count: 10, Block: 2 * time.Second,
	}).Result()
	if err != nil {
		fmt.Fprintf(os.Stderr, "读取失败：%v\n", err)
		os.Exit(3)
	}
	if len(streams) == 0 || len(streams[0].Messages) == 0 {
		fmt.Println("没有新消息")
		return
	}
	routed, dead := 0, 0
	for _, m := range streams[0].Messages {
		typ := fmt.Sprint(m.Values["type"])
		body := fmt.Sprint(m.Values["body"])
		id, cents, err := mapOrder(body)
		reason := ""
		switch {
		case err != nil:
			reason = err.Error()
		case typ != "ORDER_CREATE" && typ != "REFUND":
			reason = "未知类型"
		}
		if reason != "" {
			dead++
			fmt.Printf("DLQ  id=%s type=%-12s reason=%s\n", m.ID, typ, reason)
			if !dry {
				// 失败消息连原因一起隔离；主队列继续往前走，一条坏消息不会堵住全链路。
				_ = rdb.XAdd(ctx, &redis.XAddArgs{Stream: dlq, Values: map[string]interface{}{
					"type": typ, "body": body, "reason": reason, "source_id": m.ID,
				}}).Err()
				_ = rdb.XAck(ctx, stream, group, m.ID).Err()
			}
			continue
		}
		handler := "create"
		if typ == "REFUND" {
			handler = "refund"
		}
		routed++
		fmt.Printf("ROUTE id=%s type=%-12s handler=%-6s order_id=%d amount_cents=%d\n", m.ID, typ, handler, id, cents)
		if !dry {
			// 处理成功才确认；进程崩在确认之前，这条消息会被重新投递。
			_ = rdb.XAck(ctx, stream, group, m.ID).Err()
		}
	}
	fmt.Printf("结算：路由 %d 条，死信 %d 条，dry=%v\n", routed, dead, dry)
}

func main() {
	addr := flag.String("addr", "127.0.0.1:56394", "Redis 地址")
	db := flag.Int("db", 3, "Redis DB 编号，隔离实验数据")
	dry := flag.Bool("dry", false, "只读不确认、不写死信")
	rp := flag.Bool("replay", false, "把死信修好后重新投递")
	noSeed := flag.Bool("no-seed", false, "本次不追加种子消息")
	flag.Parse()

	rdb := redis.NewClient(&redis.Options{Addr: *addr, DB: *db, DialTimeout: 2 * time.Second})
	ctx := context.Background()
	if err := rdb.Ping(ctx).Err(); err != nil {
		fmt.Fprintf(os.Stderr, "连接失败：%v\n", err)
		os.Exit(2)
	}
	if *rp {
		replay(ctx, rdb)
		return
	}
	if !*noSeed {
		seed(ctx, rdb)
	}
	consume(ctx, rdb, *dry)
}
