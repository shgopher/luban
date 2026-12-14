package main

import (
	"database/sql"
	"fmt"
	"os"
	"strings"

	_ "github.com/go-sql-driver/mysql"
)

const (
	defaultDSN = "saga:saga123@tcp(127.0.0.1:13345)/saga245?parseTime=true"
	sagaID     = "crash-1"
)

func fail(format string, args ...any) {
	fmt.Printf("ERR "+format+"\n", args...)
	os.Exit(2)
}

func openDB(dsn string) *sql.DB {
	db, err := sql.Open("mysql", dsn)
	if err == nil {
		err = db.Ping()
	}
	if err != nil {
		fail("连接失败：%v", err)
	}
	return db
}

func exec(db *sql.DB, stmt string, args ...any) {
	if _, err := db.Exec(stmt, args...); err != nil {
		fail("SQL 失败：%v", err)
	}
}

func count(db *sql.DB) int {
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM saga_ledger WHERE saga_id=?", sagaID).Scan(&n); err != nil {
		fail("统计失败：%v", err)
	}
	return n
}

func setup(db *sql.DB) {
	exec(db, `CREATE TABLE IF NOT EXISTS saga_instance (
		saga_id VARCHAR(64) PRIMARY KEY, status VARCHAR(16) NOT NULL,
		current_step INT NOT NULL, updated_at DATETIME NOT NULL) ENGINE=InnoDB`)
	exec(db, `CREATE TABLE IF NOT EXISTS saga_step_log (
		saga_id VARCHAR(64) NOT NULL, step_name VARCHAR(64) NOT NULL,
		status VARCHAR(16) NOT NULL, retries INT NOT NULL DEFAULT 0,
		updated_at DATETIME NOT NULL, PRIMARY KEY (saga_id, step_name)) ENGINE=InnoDB`)
	exec(db, `CREATE TABLE IF NOT EXISTS saga_ledger (
		saga_id VARCHAR(64) NOT NULL, step_name VARCHAR(64) NOT NULL,
		action VARCHAR(16) NOT NULL, PRIMARY KEY (saga_id, step_name, action)) ENGINE=InnoDB`)
}

// seed 造出「第 2 步业务已做、DONE 没来得及写」的崩溃现场。
func seed(db *sql.DB) {
	exec(db, `INSERT INTO saga_instance VALUES (?, 'RUNNING', 2, NOW())
		ON DUPLICATE KEY UPDATE status='RUNNING', current_step=2, updated_at=NOW()`, sagaID)
	for _, step := range []string{"step-1", "step-2"} {
		status := "STARTED"
		if step == "step-1" {
			status = "DONE"
		}
		exec(db, `INSERT INTO saga_step_log VALUES (?, ?, ?, 0, NOW())
			ON DUPLICATE KEY UPDATE status=VALUES(status), retries=0`, sagaID, step, status)
		exec(db, `INSERT IGNORE INTO saga_ledger VALUES (?, ?, 'exec')`, sagaID, step)
	}
	fmt.Println("崩溃现场：instance=RUNNING / step-1=DONE / step-2=STARTED")
}

// recover 重放只有 STARTED 没有 DONE 的步骤，再写 DONE。
func recover(db *sql.DB) {
	rows, err := db.Query(`SELECT step_name FROM saga_step_log
		WHERE saga_id=? AND status='STARTED'`, sagaID)
	if err != nil {
		fail("查 STARTED 失败：%v", err)
	}
	var pending []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			fail("扫描失败：%v", err)
		}
		pending = append(pending, name)
	}
	rows.Close()
	before := count(db)
	for _, name := range pending {
		exec(db, `INSERT IGNORE INTO saga_ledger VALUES (?, ?, 'exec')`, sagaID, name)
		exec(db, `UPDATE saga_step_log SET status='DONE' WHERE saga_id=? AND step_name=?`, sagaID, name)
		fmt.Printf("重放 %s：DONE；流水 %d → %d（幂等键挡住重复执行）\n", name, before, count(db))
	}
}

// compensate 逆序补偿；同一批补偿跑两遍，第二遍不产生新流水。
func compensate(db *sql.DB) {
	for pass := 1; pass <= 2; pass++ {
		before := count(db)
		for _, name := range []string{"step-2", "step-1"} {
			exec(db, `INSERT IGNORE INTO saga_ledger VALUES (?, ?, 'undo')`, sagaID, name)
		}
		fmt.Printf("第 %d 遍补偿：流水 %d → %d\n", pass, before, count(db))
	}
}

// deadLetter 演示补偿三次失败后进 DEAD，交给人工，不无限重试。
func deadLetter(db *sql.DB) {
	for i := 1; i <= 3; i++ {
		fmt.Printf("↳ 第 %d 次补偿失败：订单库主从延迟\n", i)
	}
	exec(db, `UPDATE saga_step_log SET status='DEAD', retries=3
		WHERE saga_id=? AND step_name='step-1'`, sagaID)
	var status string
	if err := db.QueryRow(`SELECT status FROM saga_step_log
		WHERE saga_id=? AND step_name='step-1'`, sagaID).Scan(&status); err != nil {
		fail("查状态失败：%v", err)
	}
	fmt.Printf("saga_step_log：step-1 = %s（进死信 + 告警，不再自动重试）\n", status)
}

func main() {
	dsn := os.Getenv("SAGA_DSN")
	if dsn == "" {
		dsn = defaultDSN
	}
	if len(os.Args) > 1 && os.Args[1] == "--dry-run" {
		fmt.Println("dry-run：只打印计划，不连库、不写任何行")
		fmt.Println("计划：1) 建三张表  2) 造 STARTED 崩溃现场  3) 重放并写 DONE  4) 逆序补偿两遍  5) 三次失败进 DEAD")
		fmt.Println("退出码：0（可在发布前核对步骤，不产生副作用）")
		return
	}
	serverDSN := dsn[:strings.LastIndex(dsn, "/")] + "/"
	server := openDB(serverDSN)
	exec(server, "CREATE DATABASE IF NOT EXISTS saga245 CHARACTER SET utf8mb4")
	server.Close()

	db := openDB(dsn)
	defer db.Close()
	setup(db)
	fmt.Println("== 崩溃恢复与幂等补偿 ==")
	seed(db)
	recover(db)
	compensate(db)
	fmt.Println("\n== 失败路径：补偿三次都失败 ==")
	deadLetter(db)
}
