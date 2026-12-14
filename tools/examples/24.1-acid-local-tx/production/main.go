// 生产版：连真实 MySQL 8.0.46，演示本地事务的 A/C/I/D 与两条真实失败路径。
// DSN 从环境变量读，口令不进源码。表只用 luban241 专用表，不碰任何既有数据。
package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

// executor 让 *sql.DB / *sql.Tx / *sql.Conn 都能用同一个 mustExec。
type executor interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func mustExec(e executor, ctx context.Context, query string, args ...any) {
	_, err := e.ExecContext(ctx, query, args...)
	must(err)
}

// mysqlCode 从驱动错误里取出 MySQL 错误码（形如 "Error 1062 (23000): ..."）。
func mysqlCode(err error) string {
	if err == nil {
		return "0（无错误）"
	}
	for _, prefix := range []string{"Error 1213", "Error 1205", "Error 1062"} {
		if strings.Contains(err.Error(), prefix) {
			return strings.Fields(prefix)[1]
		}
	}
	return "其它：" + err.Error()
}

func main() {
	dsn := os.Getenv("LUBAN241_DSN")
	if dsn == "" {
		panic("请先设置 LUBAN241_DSN，格式见 README.md")
	}
	db, err := sql.Open("mysql", dsn)
	must(err)
	defer db.Close()
	db.SetMaxOpenConns(5)
	ctx := context.Background()

	// 只建、只清本演示专用表
	mustExec(db, ctx, `CREATE TABLE IF NOT EXISTS accounts241 (
		id INT PRIMARY KEY, name VARCHAR(32) NOT NULL UNIQUE, balance INT NOT NULL
	) ENGINE=InnoDB`)
	mustExec(db, ctx, "DELETE FROM accounts241")
	mustExec(db, ctx, "INSERT INTO accounts241(id,name,balance) VALUES (1,'A',1000),(2,'B',1000)")
	fmt.Println("MySQL 8.0.46 · 表 accounts241 就绪，A=1000 B=1000")

	bal := func(id int) int {
		var v int
		must(db.QueryRowContext(ctx, "SELECT balance FROM accounts241 WHERE id=?", id).Scan(&v))
		return v
	}

	// A 原子性：一整笔提交，两条 UPDATE 都生效
	tx, err := db.BeginTx(ctx, nil)
	must(err)
	mustExec(tx, ctx, "UPDATE accounts241 SET balance=balance-100 WHERE id=1")
	mustExec(tx, ctx, "UPDATE accounts241 SET balance=balance+100 WHERE id=2")
	must(tx.Commit())
	fmt.Printf("A 原子性：提交后 A=%d B=%d（合计恒为 2000）\n", bal(1), bal(2))

	// A 原子性：中途失败回滚，第一条 UPDATE 也要撤销
	tx, err = db.BeginTx(ctx, nil)
	must(err)
	mustExec(tx, ctx, "UPDATE accounts241 SET balance=balance-50 WHERE id=1")
	_, err = tx.ExecContext(ctx, "INSERT INTO accounts241(id,name,balance) VALUES (1,'dup',0)")
	code := mysqlCode(err)
	must(tx.Rollback())
	fmt.Printf("A 回滚：重复主键错误码=%s，回滚后 A=%d（50 没扣掉）\n", code, bal(1))

	// C 一致性：唯一键约束挡住脏数据
	_, err = db.ExecContext(ctx, "INSERT INTO accounts241(id,name,balance) VALUES (3,'A',999)")
	fmt.Printf("C 一致性：向唯一键 name 插入重复值，错误码=%s，被拒绝\n", mysqlCode(err))

	// I 隔离性：READ COMMITTED 下，会话 2 提交后会话 1 能读到新值
	c1, err := db.Conn(ctx)
	must(err)
	defer c1.Close()
	c2, err := db.Conn(ctx)
	must(err)
	defer c2.Close()
	mustExec(c1, ctx, "SET SESSION TRANSACTION ISOLATION LEVEL READ COMMITTED")
	mustExec(c1, ctx, "START TRANSACTION")
	before := 0
	must(c1.QueryRowContext(ctx, "SELECT balance FROM accounts241 WHERE id=1").Scan(&before))
	mustExec(c2, ctx, "UPDATE accounts241 SET balance=balance+7 WHERE id=1") // c2 自动提交
	after := 0
	must(c1.QueryRowContext(ctx, "SELECT balance FROM accounts241 WHERE id=1").Scan(&after))
	mustExec(c1, ctx, "COMMIT")
	fmt.Printf("I 隔离性(RC)：会话1 两次读 A：%d → %d（读到了会话2已提交的 +7）\n", before, after)

	// 恢复初值，给失败路径用
	mustExec(db, ctx, "UPDATE accounts241 SET balance=1000 WHERE id IN (1,2)")

	// 失败路径 1：锁等待超时 1205。c1 持锁不提交，c2 等待超过 innodb_lock_wait_timeout
	mustExec(c1, ctx, "SET SESSION innodb_lock_wait_timeout=1")
	mustExec(c1, ctx, "START TRANSACTION")
	mustExec(c1, ctx, "SELECT balance FROM accounts241 WHERE id=1 FOR UPDATE") // 持排他锁
	_, err = c2.ExecContext(ctx, "UPDATE accounts241 SET balance=balance+1 WHERE id=1")        // 阻塞后超时
	fmt.Printf("失败路径1：锁等待超时，错误码=%s（等待 1 秒放弃）\n", mysqlCode(err))
	mustExec(c1, ctx, "ROLLBACK")

	// 失败路径 2：死锁 1213。两个会话互持对方想要的锁
	// 先把超时恢复默认，避免死锁检测还没触发就先按 1205 超时
	mustExec(c1, ctx, "SET SESSION innodb_lock_wait_timeout=50")
	mustExec(c2, ctx, "SET SESSION innodb_lock_wait_timeout=50")
	mustExec(c1, ctx, "START TRANSACTION")
	mustExec(c2, ctx, "START TRANSACTION")
	mustExec(c1, ctx, "UPDATE accounts241 SET balance=balance-1 WHERE id=1") // c1 锁 1
	mustExec(c2, ctx, "UPDATE accounts241 SET balance=balance-1 WHERE id=2") // c2 锁 2
	// 两条交叉 UPDATE 必须并发发出，才能形成「你等我、我等你」的环
	e1c, e2c := make(chan error, 1), make(chan error, 1)
	go func() { _, e := c1.ExecContext(ctx, "UPDATE accounts241 SET balance=balance-1 WHERE id=2"); e1c <- e }() // c1 要 2
	go func() { _, e := c2.ExecContext(ctx, "UPDATE accounts241 SET balance=balance-1 WHERE id=1"); e2c <- e }() // c2 要 1
	e1, e2 := <-e1c, <-e2c
	fmt.Printf("失败路径2：死锁，c1 错误码=%s / c2 错误码=%s（InnoDB 回滚其中一个）\n", mysqlCode(e1), mysqlCode(e2))
	_, _ = c1.ExecContext(ctx, "ROLLBACK")
	_, _ = c2.ExecContext(ctx, "ROLLBACK")

	// 持久性参数：synchronous_commit 的 MySQL 对应项
	var syncVal string
	must(db.QueryRowContext(ctx, "SHOW VARIABLES LIKE 'innodb_flush_log_at_trx_commit'").Scan(new(string), &syncVal))
	fmt.Printf("D 持久性：innodb_flush_log_at_trx_commit=%s（1=每次提交 fsync）\n", syncVal)

	// 可退：只提示，不自动执行删除
	fmt.Println("可退：DROP TABLE accounts241（本演示只清自己的表，未删任何既有对象）")
	_ = time.Now
}
