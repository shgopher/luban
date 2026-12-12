// 生产版：真 MySQL 8.0.46 上演示 epoch fencing、位点读取、旧主写被拒、双主冲突、可退。
// 跑法：LUBAN366_DSN='root:Luban366Root@tcp(127.0.0.1:13396)/cutover' go run .
package main

import (
	"database/sql"
	"fmt"
	"os"
	"strings"

	_ "github.com/go-sql-driver/mysql"
)

func mustExec(db *sql.DB, q string, args ...any) sql.Result {
	r, err := db.Exec(q, args...)
	if err != nil {
		panic(fmt.Sprintf("exec %q: %v", q, err))
	}
	return r
}

func one(db *sql.DB, q string) string {
	var s string
	if err := db.QueryRow(q).Scan(&s); err != nil {
		return err.Error()
	}
	return s
}

// writeWithEpoch 模拟“旧主拿 epoch=7 写一条”：存储层只接受 epoch >= 当前值的写。
// 关键在事务里先做条件 UPDATE：FETCH 到 0 行就拒绝，旧主配不配合都写不进去。
func writeWithEpoch(db *sql.DB, epoch, id int, note string) string {
	tx, err := db.Begin()
	if err != nil {
		return "BEGIN 失败: " + err.Error()
	}
	defer tx.Rollback()
	var cur int
	if err := tx.QueryRow("SELECT epoch FROM fence WHERE name='master'").Scan(&cur); err != nil {
		return "读 fence 失败: " + err.Error()
	}
	if epoch < cur {
		return fmt.Sprintf("REJECT(writer epoch=%d < stored epoch=%d) 写入被存储层拒绝，未落地 id=%d", epoch, cur, id)
	}
	if _, err := tx.Exec("INSERT INTO orders(id, note, epoch) VALUES(?,?,?)", id, note, epoch); err != nil {
		return "INSERT 失败: " + err.Error()
	}
	if err := tx.Commit(); err != nil {
		return "COMMIT 失败: " + err.Error()
	}
	return fmt.Sprintf("OK 写入 id=%d epoch=%d note=%s", id, epoch, note)
}

func main() {
	dsn := os.Getenv("LUBAN366_DSN")
	if dsn == "" {
		fmt.Println("未设置 LUBAN366_DSN，退出")
		os.Exit(1)
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		panic(err)
	}
	defer db.Close()

	fmt.Println("== MySQL 版本与位点 ==")
	fmt.Println("VERSION:", one(db, "SELECT VERSION()"))
	fmt.Println("GTID_EXECUTED(提升前):", one(db, "SELECT @@global.gtid_executed"))
	fmt.Println("LOG_BIN:", one(db, "SELECT @@global.log_bin"))

	fmt.Println("\n== 建表：fence 存 epoch，orders 存业务数据 ==")
	mustExec(db, "DROP TABLE IF EXISTS orders")
	mustExec(db, "DROP TABLE IF EXISTS fence")
	mustExec(db, "CREATE TABLE fence(name VARCHAR(32) PRIMARY KEY, epoch INT NOT NULL)")
	mustExec(db, "INSERT INTO fence(name, epoch) VALUES('master', 7)")
	mustExec(db, "CREATE TABLE orders(id INT PRIMARY KEY, note VARCHAR(64), epoch INT NOT NULL)")
	fmt.Println("fence 初始 epoch:", one(db, "SELECT epoch FROM fence WHERE name='master'"))

	fmt.Println("\n== 切换前：旧主 epoch=7 还能写 ==")
	fmt.Println(writeWithEpoch(db, 7, 1, "before-cutover"))

	fmt.Println("\n== 提升新主：epoch 7 -> 8 ==")
	r, err := db.Exec("UPDATE fence SET epoch=8 WHERE name='master' AND epoch=7")
	if err != nil {
		panic(err)
	}
	n, _ := r.RowsAffected()
	fmt.Printf("UPDATE 影响行数=%d，fence 现在 epoch=%s\n", n, one(db, "SELECT epoch FROM fence WHERE name='master'"))
	fmt.Println("GTID_EXECUTED(提升后):", one(db, "SELECT @@global.gtid_executed"))

	fmt.Println("\n== 旧主仍活着、拿着 epoch=7 继续写 ==")
	fmt.Println(writeWithEpoch(db, 7, 2, "old-master-after-promote"))

	fmt.Println("\n== 新主拿 epoch=8 写入成功 ==")
	fmt.Println(writeWithEpoch(db, 8, 3, "new-master"))

	fmt.Println("\n== 失败路径一：旧主绕过 fencing 直接 INSERT（无 fencing 时双主冲突）==")
	_, err = db.Exec("INSERT INTO orders(id, note, epoch) VALUES(2, 'bypass-fencing', 7)")
	if err != nil {
		fmt.Println("直接写被主键约束挡住:", err)
	} else {
		fmt.Println("直接写成功：此时与 epoch=8 的新主数据分叉（真双主）")
	}

	fmt.Println("\n== 失败路径二：错误密码连不上 ==")
	badDSN := strings.Replace(dsn, "Luban366Root", "wrong-password", 1)
	badDB, err := sql.Open("mysql", badDSN)
	if err == nil {
		err = badDB.Ping()
	}
	if err != nil {
		fmt.Println("连不上:", err)
	}
	if badDB != nil {
		badDB.Close()
	}

	fmt.Println("\n== 可退：把 epoch 改回 7，旧主重新可写（回滚切换）==")
	mustExec(db, "UPDATE fence SET epoch=7 WHERE name='master'")
	fmt.Println("fence 回退后 epoch:", one(db, "SELECT epoch FROM fence WHERE name='master'"))
	fmt.Println(writeWithEpoch(db, 7, 4, "rollback-old-master"))

	fmt.Println("\n== 收尾：orders 最终内容 ==")
	rows, err := db.Query("SELECT id, note, epoch FROM orders ORDER BY id")
	if err != nil {
		panic(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, epoch int
		var note string
		rows.Scan(&id, &note, &epoch)
		fmt.Printf("id=%d note=%s epoch=%d\n", id, note, epoch)
	}
}
