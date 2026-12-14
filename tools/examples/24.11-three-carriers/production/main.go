// 24.11 生产版：真实 MySQL 承载的 CDC 载体。
// 演示三步骨架在真实组件上怎么落地：回查业务表 + 唯一索引幂等去重 + 幽灵事件丢弃。
// 版本钉死：MySQL 8.0.46 / Go 1.21+。所有操作只碰独立的 luban2411 库，不动别人的表。
package main

import (
	"database/sql"
	"fmt"
	"os"
	"strings"

	_ "github.com/go-sql-driver/mysql"
)

const defaultDSN = "saga:saga123@tcp(127.0.0.1:13345)/luban2411?parseTime=true"

func fail(format string, args ...any) {
	fmt.Printf("ERR "+format+"\n", args...)
	os.Exit(2)
}

func compactErr(err error) string {
	s := err.Error()
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return s
}

func openDB() *sql.DB {
	dsn := defaultDSN
	if v := os.Getenv("LUBAN2411_DSN"); v != "" {
		dsn = v
	}
	db, err := sql.Open("mysql", dsn)
	if err == nil {
		err = db.Ping()
	}
	if err != nil {
		fail("连接失败：%v", compactErr(err))
	}
	return db
}

func exec(db *sql.DB, stmt string, args ...any) {
	if _, err := db.Exec(stmt, args...); err != nil {
		fail("SQL 失败：%v", compactErr(err))
	}
}

// setup 建独立库和表。TRUNCATE 只清自己的演示表，不删表、不碰别处数据。
func setup(db *sql.DB) {
	exec(db, `CREATE DATABASE IF NOT EXISTS luban2411`)
	exec(db, `USE luban2411`)
	exec(db, `CREATE TABLE IF NOT EXISTS orders2411 (
		order_id VARCHAR(32) PRIMARY KEY, status VARCHAR(16) NOT NULL, amount INT NOT NULL) ENGINE=InnoDB`)
	exec(db, `CREATE TABLE IF NOT EXISTS applied2411 (
		event_id VARCHAR(64) PRIMARY KEY, order_id VARCHAR(32) NOT NULL,
		applied_at DATETIME NOT NULL DEFAULT NOW()) ENGINE=InnoDB`)
	exec(db, `TRUNCATE TABLE orders2411`)
	exec(db, `TRUNCATE TABLE applied2411`)
	fmt.Println("setup：建好 orders2411 / applied2411，两张表已清空")
}

// checkStatus 回查关键事务：业务表里到底有没有这笔、状态是不是 PAID。
func checkStatus(db *sql.DB, orderID string) (string, bool) {
	var s string
	err := db.QueryRow(`SELECT status FROM orders2411 WHERE order_id=?`, orderID).Scan(&s)
	if err != nil {
		return "", false
	}
	return s, s == "PAID"
}

// applyDownstream 执行子事务：用唯一索引挡重复。返回本次是否真的插入。
func applyDownstream(db *sql.DB, eventID, orderID string) bool {
	_, err := db.Exec(`INSERT INTO applied2411(event_id, order_id) VALUES(?,?)`, eventID, orderID)
	if err != nil {
		if strings.Contains(err.Error(), "1062") {
			return false // 唯一索引命中：重复投递，跳过
		}
		fail("下游写入失败：%v", compactErr(err))
	}
	return true
}

// monitor 是监测服务：把事件流过一遍三步骨架。events 格式 "eventId:orderId"。
func monitor(db *sql.DB, dryrun bool, events []string) {
	exec(db, `USE luban2411`)
	done := 0
	for _, raw := range events {
		parts := strings.SplitN(raw, ":", 2)
		eventID, orderID := parts[0], parts[1]
		status, ok := checkStatus(db, orderID)
		if !ok {
			fmt.Printf("  事件 %s → 回查业务表 status=%q（非 PAID / 不存在）→ 丢弃幽灵事件\n", eventID, status)
			continue
		}
		if dryrun {
			fmt.Printf("  事件 %s → 回查 PAID；dryrun 只回查不写库 → 跳过\n", eventID)
			continue
		}
		if applyDownstream(db, eventID, orderID) {
			fmt.Printf("  事件 %s → 回查 PAID、唯一索引未命中 → 执行子事务\n", eventID)
			done++
		} else {
			fmt.Printf("  事件 %s → 回查 PAID、唯一索引命中(1062) → 幂等跳过\n", eventID)
		}
	}
	var n int
	db.QueryRow(`SELECT COUNT(*) FROM applied2411`).Scan(&n)
	fmt.Printf("  → 本次执行 %d 个子事务，applied2411 共 %d 行\n", done, n)
}

func main() {
	if len(os.Args) < 2 {
		fail("用法：go run . setup|commit|rollback|ghost|dup|dryrun")
	}
	mode := os.Args[1]
	db := openDB()
	defer db.Close()

	switch mode {
	case "setup":
		setup(db)
	case "commit":
		// 场景 A：关键事务提交 → 业务表里出现 PAID 订单，binlog 里才有事件。
		exec(db, `USE luban2411`)
		exec(db, `INSERT INTO orders2411(order_id,status,amount) VALUES('o-1','PAID',100)
			ON DUPLICATE KEY UPDATE status=VALUES(status),amount=VALUES(amount)`)
		fmt.Println("commit：事务已提交，orders2411 里 o-1=PAID（binlog 中可见）")
	case "rollback":
		// 场景 B：事务回滚 → 业务表没这行，binlog 也不会有这条变更。
		exec(db, `USE luban2411`)
		tx, err := db.Begin()
		if err != nil {
			fail("开启事务失败：%v", compactErr(err))
		}
		if _, err = tx.Exec(`INSERT INTO orders2411(order_id,status,amount) VALUES('o-ghost','PAID',999)`); err != nil {
			fail("写事务失败：%v", compactErr(err))
		}
		if err = tx.Rollback(); err != nil {
			fail("回滚失败：%v", compactErr(err))
		}
		fmt.Println("rollback：o-ghost 事务已回滚，orders2411 里没有这行（binlog 中无事件）")
	case "ghost":
		// 幽灵事件：业务没成功，事件却来了。回查把它挡住。
		fmt.Println("ghost：事件 e-ghost:o-ghost 到达，但业务已回滚：")
		monitor(db, false, []string{"e-ghost:o-ghost"})
	case "dup":
		// 重复投递：同一事件两次，第二次被唯一索引挡住。
		fmt.Println("dup：事件 e-1 被投递两次（位点回退 / 多消费者）：")
		monitor(db, false, []string{"e-1:o-1", "e-1:o-1"})
	case "dryrun":
		// 可退开关：只回查不写库，用于核对链路而不真实执行下游。
		fmt.Println("dryrun：只回查不写库（可退开关）：")
		monitor(db, true, []string{"e-1:o-1", "e-ghost:o-ghost"})
	default:
		fail("未知模式：" + mode)
	}
}
