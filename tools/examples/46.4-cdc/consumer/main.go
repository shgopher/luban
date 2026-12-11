// 下游消费者：把 Debezium 事件按主键 upsert 到 orders_view。
// 跑两遍，第二遍是"重复投递"，行数不变——这就是幂等。
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/segmentio/kafka-go"
)

type event struct {
	Op     string          `json:"op"`
	Before json.RawMessage `json:"before"`
	After  json.RawMessage `json:"after"`
}

type row struct {
	ID      int64  `json:"id"`
	UserID  int64  `json:"user_id"`
	Status  string `json:"status"`
	Amount  string `json:"amount"`
	Channel string `json:"channel"`
}

func main() {
	dsn := os.Getenv("DSN")
	if dsn == "" {
		dsn = "root:root@tcp(127.0.0.1:13316)/shop?parseTime=true"
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	ctx := context.Background()
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS orders_view (
		id BIGINT PRIMARY KEY, user_id BIGINT NOT NULL, status VARCHAR(16) NOT NULL,
		amount DECIMAL(10,2) NOT NULL, channel VARCHAR(16) NOT NULL DEFAULT '') ENGINE=InnoDB`); err != nil {
		log.Fatal(err)
	}

	r := kafka.NewReader(kafka.ReaderConfig{
		Brokers:   []string{"127.0.0.1:19092"},
		Topic:     "shop.shop.orders",
		Partition: 0,
		MinBytes:  1,
		MaxBytes:  10 << 20,
	})
	defer r.Close()
	if err := r.SetOffset(kafka.FirstOffset); err != nil { // 每次都从头上重放，模拟"重复投递"
		log.Fatal(err)
	}

	inserted, updated, deleted, events := 0, 0, 0, 0
	for {
		cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		m, err := r.ReadMessage(cctx)
		cancel()
		if err != nil {
			break // 3 秒没有新事件，认为这一轮回放结束
		}
		if m.Value == nil { // tombstone，删除事件的墓碑，不需要处理
			continue
		}
		var e event
		if err := json.Unmarshal(m.Value, &e); err != nil {
			log.Fatalf("解不出事件: %v", err)
		}
		events++
		switch e.Op {
		case "c", "u", "r": // create / update / snapshot read 都按 upsert 处理
			var v row
			if err := json.Unmarshal(e.After, &v); err != nil {
				log.Fatalf("解不出 after: %v", err)
			}
			res, err := db.ExecContext(ctx, `INSERT INTO orders_view (id,user_id,status,amount,channel)
				VALUES (?,?,?,?,?) ON DUPLICATE KEY UPDATE
				user_id=VALUES(user_id), status=VALUES(status), amount=VALUES(amount), channel=VALUES(channel)`,
				v.ID, v.UserID, v.Status, v.Amount, v.Channel)
			if err != nil {
				log.Fatalf("写目标表失败: %v", err)
			}
			n, _ := res.RowsAffected()
			if n == 1 {
				inserted++
			} else { // MySQL：ON DUPLICATE KEY UPDATE 命中已存在的行时返回 2
				updated++
			}
		case "d":
			var v row
			if err := json.Unmarshal(e.Before, &v); err != nil {
				log.Fatalf("解不出 before: %v", err)
			}
			if _, err := db.ExecContext(ctx, `DELETE FROM orders_view WHERE id=?`, v.ID); err != nil {
				log.Fatal(err)
			}
			deleted++
		}
	}

	var rows int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM orders_view`).Scan(&rows); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("回放结束：事件 %d 条（新增 %d / 覆盖 %d / 删除 %d），orders_view 现有 %d 行\n",
		events, inserted, updated, deleted, rows)
}
