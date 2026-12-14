package main

import (
	"database/sql"
	"fmt"
	"os"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

const defaultDSN = "outbox:saga123@tcp(127.0.0.1:13346)/outbox246?parseTime=true"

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

func openDB(dsn string) *sql.DB {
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

func balance(db *sql.DB, acct string) int64 {
	var n int64
	if err := db.QueryRow(`SELECT balance FROM accounts246 WHERE acct=?`, acct).Scan(&n); err != nil {
		fail("查余额失败：%v", compactErr(err))
	}
	return n
}

// setup 建表并把测试账户钉回固定值；全程 upsert，不删任何行或表。
func setup(db *sql.DB) {
	exec(db, `CREATE TABLE IF NOT EXISTS accounts246 (
		acct VARCHAR(32) PRIMARY KEY, balance BIGINT NOT NULL) ENGINE=InnoDB`)
	exec(db, `CREATE TABLE IF NOT EXISTS outbox246 (
		msg_id VARCHAR(64) PRIMARY KEY, topic VARCHAR(64) NOT NULL, payload VARCHAR(128) NOT NULL,
		status TINYINT NOT NULL DEFAULT 0, retries INT NOT NULL DEFAULT 0,
		created_at DATETIME NOT NULL DEFAULT NOW(), KEY idx_pending(status, created_at)) ENGINE=InnoDB`)
	exec(db, `CREATE TABLE IF NOT EXISTS consumed246 (
		msg_id VARCHAR(64) PRIMARY KEY, state TINYINT NOT NULL DEFAULT 1,
		consumed_at DATETIME NOT NULL DEFAULT NOW()) ENGINE=InnoDB`)
	exec(db, `INSERT INTO accounts246 VALUES('alice',1000),('bob',0)
		ON DUPLICATE KEY UPDATE balance=VALUES(balance)`)
}

// transfer 把扣款、入账、写 outbox 放进同一个本地事务：要么全成，要么全回滚。
func transfer(db *sql.DB, msgID string) (rolledBackErr string) {
	tx, err := db.Begin()
	if err != nil {
		fail("开启事务失败：%v", compactErr(err))
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`UPDATE accounts246 SET balance=balance-100 WHERE acct='alice' AND balance>=100`); err != nil {
		fail("扣款失败：%v", compactErr(err))
	}
	if _, err = tx.Exec(`UPDATE accounts246 SET balance=balance+100 WHERE acct='bob'`); err != nil {
		fail("入账失败：%v", compactErr(err))
	}
	if _, err = tx.Exec(`INSERT INTO outbox246(msg_id,topic,payload,status,retries) VALUES(?,?,?,0,0)`,
		msgID, "account.transferred", "alice→bob 100元"); err != nil {
		return compactErr(err)
	}
	if err = tx.Commit(); err != nil {
		fail("提交失败：%v", compactErr(err))
	}
	return ""
}

func status(db *sql.DB, msgID string) (int, int) {
	var st, rt int
	if err := db.QueryRow(`SELECT status,retries FROM outbox246 WHERE msg_id=?`, msgID).Scan(&st, &rt); err != nil {
		fail("查状态失败：%v", compactErr(err))
	}
	return st, rt
}

func markSent(db *sql.DB, msgID string) {
	exec(db, `UPDATE outbox246 SET status=1 WHERE msg_id=?`, msgID)
}

// consume 靠 consumed246 的主键做幂等：state 0→1 的一条 UPDATE 只有第一次影响 1 行。
func consume(db *sql.DB, msgID string) string {
	res, err := db.Exec(`UPDATE consumed246 SET state=1, consumed_at=NOW() WHERE msg_id=? AND state=0`, msgID)
	if err != nil {
		fail("消费失败：%v", compactErr(err))
	}
	n, _ := res.RowsAffected()
	if n == 1 {
		return "首次消费：发积分"
	}
	return "重复消息：幂等挡住，丢弃"
}

func main() {
	dsn := defaultDSN
	if v := os.Getenv("OUTBOX_DSN"); v != "" {
		dsn = v
	}
	if len(os.Args) > 1 && os.Args[1] == "--dry-run" {
		fmt.Println("dry-run：只打印计划，不连库、不写任何行")
		fmt.Println("  1. CREATE TABLE IF NOT EXISTS accounts246 / outbox246 / consumed246")
		fmt.Println("  2. 同一本地事务：alice-100 / bob+100 / INSERT outbox(status=NEW)")
		fmt.Println("  3. relay：投递 → UPDATE status=SENT；消费端按 msg_id 幂等")
		return
	}

	db := openDB(dsn)
	defer db.Close()

	runTag := fmt.Sprintf("%d", time.Now().UnixNano())
	m1, m2 := runTag+"-1", runTag+"-2"
	N := func(s string) string { return strings.ReplaceAll(s, runTag, "RUN") }

	fmt.Println("== 本地事务：扣款 + 写 outbox 同一事务 ==")
	setup(db)
	exec(db, `INSERT INTO consumed246(msg_id,state) VALUES(?,0) ON DUPLICATE KEY UPDATE state=0`, m1)
	if rb := transfer(db, m1); rb != "" {
		fail("意外回滚：%s", rb)
	}
	fmt.Printf("  提交后：alice=%d bob=%d\n", balance(db, "alice"), balance(db, "bob"))
	st, rt := status(db, m1)
	fmt.Printf("  outbox %s：status=%d(NEW) retries=%d\n", N(m1), st, rt)

	fmt.Println("\n== relay 投递 + 消费端幂等 ==")
	fmt.Printf("  relay：投递 %s 到 MQ → status=SENT(1)\n", N(m1))
	markSent(db, m1)
	fmt.Printf("  消费 %s：%s\n", N(m1), consume(db, m1))
	fmt.Printf("  消费 %s：%s\n", N(m1), consume(db, m1))

	fmt.Println("\n== 重复投递窗口：status 更新失败后重发 ==")
	exec(db, `INSERT INTO consumed246(msg_id,state) VALUES(?,0) ON DUPLICATE KEY UPDATE state=0`, m2)
	if rb := transfer(db, m2); rb != "" {
		fail("意外回滚：%s", rb)
	}
	fmt.Printf("  第1轮：投递 %s 成功，但 UPDATE status 失败 → 仍 NEW(0)，retries+1\n", N(m2))
	exec(db, `UPDATE outbox246 SET retries=retries+1 WHERE msg_id=?`, m2)
	fmt.Printf("  第2轮：重投 %s → status=SENT(1)\n", N(m2))
	markSent(db, m2)
	fmt.Printf("  消费 %s：%s\n", N(m2), consume(db, m2))
	fmt.Printf("  消费 %s：%s\n", N(m2), consume(db, m2))
	st, rt = status(db, m2)
	fmt.Printf("  outbox %s：status=%d(SENT) retries=%d\n", N(m2), st, rt)

	fmt.Println("\n== 失败路径1：业务重复提交撞唯一键 ==")
	before := balance(db, "alice")
	rb := transfer(db, m1)
	fmt.Printf("  重复提交 %s → ERROR 1062：%s\n", N(m1), N(rb))
	fmt.Printf("  事务回滚：alice 提交前=%d 提交后=%d（没有再次扣款）\n", before, balance(db, "alice"))
}
