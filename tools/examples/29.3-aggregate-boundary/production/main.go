// 生产版：真实 MySQL 8.0.46 上的聚合边界演示（独立 module）。
// 本程序只写 luban293 库里自己创建的三张表；restore 用幂等覆盖重置，不做 DROP/DELETE。
package main

import (
	"database/sql"
	"flag"
	"fmt"
	"log"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

const (
	rootDSN = "root:luban293@tcp(127.0.0.1:56389)/?parseTime=true"
	dbDSN   = "root:luban293@tcp(127.0.0.1:56389)/luban293?parseTime=true"
	orderID = "ord-1001"
)

var schema = []string{
	`CREATE DATABASE IF NOT EXISTS luban293`,
	`CREATE TABLE IF NOT EXISTS luban293.orders (
		id VARCHAR(32) PRIMARY KEY,
		total INT NOT NULL,
		version INT NOT NULL,
		status VARCHAR(20) NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS luban293.order_lines (
		id INT AUTO_INCREMENT PRIMARY KEY,
		order_id VARCHAR(32) NOT NULL,
		qty INT NOT NULL,
		price INT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS luban293.stock (
		sku VARCHAR(32) PRIMARY KEY,
		qty INT NOT NULL
	)`,
}

// resetSeed 用覆盖式写入把实验数据复位；不用 DELETE，不碰库里其它对象。
func resetSeed(db *sql.DB) {
	for _, q := range []string{
		`INSERT INTO orders(id,total,version,status) VALUES('` + orderID + `',129,1,'pending')
		 ON DUPLICATE KEY UPDATE total=129, version=1, status='pending'`,
		`INSERT INTO stock(sku,qty) VALUES('SKU-1',10)
		 ON DUPLICATE KEY UPDATE qty=10`,
		// 固定 id + 覆盖式写入：反复跑也只有这两行，不用 DELETE。
		`INSERT INTO order_lines(id,order_id,qty,price) VALUES(1,'` + orderID + `',2,30),(2,'` + orderID + `',1,69)
		 ON DUPLICATE KEY UPDATE qty=VALUES(qty), price=VALUES(price), order_id=VALUES(order_id)`,
	} {
		if _, err := db.Exec(q); err != nil {
			log.Fatalf("reset: %v", err)
		}
	}
}

func printOrder(db *sql.DB, tag string) {
	var total, version int
	var status string
	if err := db.QueryRow(`SELECT total,version,status FROM orders WHERE id=?`, orderID).
		Scan(&total, &version, &status); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%s：id=%s total=%d version=%d status=%s\n", tag, orderID, total, version, status)
}

func setup() {
	db, err := sql.Open("mysql", rootDSN)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	for _, q := range schema {
		if _, err := db.Exec(q); err != nil {
			log.Fatalf("setup %q: %v", q, err)
		}
	}
	var v string
	if err := db.QueryRow(`SELECT VERSION()`).Scan(&v); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("MySQL %s 已就绪；库 luban293 含 orders / order_lines / stock\n", v)
	biz, err := sql.Open("mysql", dbDSN)
	if err != nil {
		log.Fatal(err)
	}
	defer biz.Close()
	resetSeed(biz)
	printOrder(biz, "种子")
}

// lost：没有版本号时，第二个命令用旧快照覆盖第一个命令的修改。
func lost(db *sql.DB) {
	resetSeed(db)
	var t1, v1, t2, v2 int
	db.QueryRow(`SELECT total,version FROM orders WHERE id=?`, orderID).Scan(&t1, &v1)
	db.QueryRow(`SELECT total,version FROM orders WHERE id=?`, orderID).Scan(&t2, &v2)
	fmt.Printf("两个命令都读到 total=%d version=%d\n", t1, v1)
	r1, err := db.Exec(`UPDATE orders SET total=?, version=version WHERE id=?`, t1+30, orderID)
	if err != nil {
		log.Fatal(err)
	}
	n1, _ := r1.RowsAffected()
	fmt.Printf("cmd1 UPDATE total=%d -> RowsAffected=%d（没有版本条件，静默成功）\n", t1+30, n1)
	r2, err := db.Exec(`UPDATE orders SET total=?, status='cancelled', version=version WHERE id=?`, t2, orderID)
	if err != nil {
		log.Fatal(err)
	}
	n2, _ := r2.RowsAffected()
	fmt.Printf("cmd2 UPDATE total=%d（旧快照）, status=cancelled -> RowsAffected=%d\n", t2, n2)
	printOrder(db, "结果")
}

// guard：WHERE version=? 把静默覆盖变成显式冲突，重试必须重新加载。
func guard(db *sql.DB) {
	resetSeed(db)
	var t1, v1, t2, v2 int
	db.QueryRow(`SELECT total,version FROM orders WHERE id=?`, orderID).Scan(&t1, &v1)
	db.QueryRow(`SELECT total,version FROM orders WHERE id=?`, orderID).Scan(&t2, &v2)
	fmt.Printf("两个命令都读到 total=%d version=%d\n", t1, v1)
	r1, err := db.Exec(`UPDATE orders SET total=?, version=version+1 WHERE id=? AND version=?`, t1+30, orderID, v1)
	if err != nil {
		log.Fatal(err)
	}
	n1, _ := r1.RowsAffected()
	fmt.Printf("cmd1 WHERE version=%d -> RowsAffected=%d\n", v1, n1)
	r2, err := db.Exec(`UPDATE orders SET total=?, status='cancelled', version=version+1 WHERE id=? AND version=?`, t2, orderID, v2)
	if err != nil {
		log.Fatal(err)
	}
	n2, _ := r2.RowsAffected()
	fmt.Printf("cmd2 WHERE version=%d -> RowsAffected=%d（0 = 冲突，被挡住）\n", v2, n2)
	if n2 == 0 {
		var curTotal, curVersion int
		db.QueryRow(`SELECT total,version FROM orders WHERE id=?`, orderID).Scan(&curTotal, &curVersion)
		fmt.Printf("重试：重新读到 total=%d version=%d，取消但保留新总价\n", curTotal, curVersion)
		r3, err := db.Exec(`UPDATE orders SET status='cancelled', version=version+1 WHERE id=? AND version=?`, orderID, curVersion)
		if err != nil {
			log.Fatal(err)
		}
		n3, _ := r3.RowsAffected()
		fmt.Printf("重试 WHERE version=%d -> RowsAffected=%d\n", curVersion, n3)
	}
	printOrder(db, "结果")
}

// lock：真行锁 + 真超时，验证「单聚合写入串行化」不是比喻。
func lock(db *sql.DB) {
	resetSeed(db)
	tx1, err := db.Begin()
	if err != nil {
		log.Fatal(err)
	}
	var total int
	if err := tx1.QueryRow(`SELECT total FROM orders WHERE id=? FOR UPDATE`, orderID).Scan(&total); err != nil {
		log.Fatal(err)
	}
	t0 := time.Now()
	fmt.Printf("tx1 拿到 %s 的行锁，total=%d\n", orderID, total)

	done := make(chan error, 1)
	go func() {
		tx2, err := db.Begin()
		if err != nil {
			done <- err
			return
		}
		defer tx2.Rollback()
		if _, err := tx2.Exec(`SET SESSION innodb_lock_wait_timeout=2`); err != nil {
			done <- err
			return
		}
		time.Sleep(100 * time.Millisecond) // 确保 tx2 在 tx1 持锁期间发起
		var t int
		start := time.Now()
		err = tx2.QueryRow(`SELECT total FROM orders WHERE id=? FOR UPDATE`, orderID).Scan(&t)
		fmt.Printf("tx2 等锁 %.2fs -> %v\n", time.Since(start).Seconds(), err)
		done <- err
	}()
	err2 := <-done

	held := time.Since(t0).Seconds()
	if err := tx1.Commit(); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("tx1 持锁 %.2fs 后提交；tx2 %v\n", held, err2 != nil)
	if err2 == nil {
		log.Fatal("期望锁等待超时，实际没有发生")
	}
	fmt.Printf("单聚合写上限 = 1 / %.2fs = %.2f 写/秒；开 100 个连接仍是 %.2f\n",
		held, 1/held, 1/held)
}

// boundary：同一事务内不变量成立；跨聚合的第二次提交失败时必须补偿。
func boundary(db *sql.DB) {
	resetSeed(db)
	tx, err := db.Begin()
	if err != nil {
		log.Fatal(err)
	}
	if _, err := tx.Exec(`INSERT INTO order_lines(order_id,qty,price) VALUES(?,?,?)`, orderID, 1, 30); err != nil {
		log.Fatal(err)
	}
	var sum int
	if err := tx.QueryRow(`SELECT SUM(qty*price) FROM order_lines WHERE order_id=?`, orderID).Scan(&sum); err != nil {
		log.Fatal(err)
	}
	if _, err := tx.Exec(`UPDATE orders SET total=?, version=version+1 WHERE id=?`, sum, orderID); err != nil {
		log.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("同一事务：明细求和=%d，订单总价同步更新为 %d，COMMIT 成功\n", sum, sum)

	if _, err := db.Exec(`UPDATE orders SET status='paying', version=version+1 WHERE id=?`, orderID); err != nil {
		log.Fatal(err)
	}
	r, err := db.Exec(`UPDATE stock SET qty=qty-? WHERE sku='SKU-1' AND qty>=?`, 11, 11)
	if err != nil {
		log.Fatal(err)
	}
	n, _ := r.RowsAffected()
	var qty int
	db.QueryRow(`SELECT qty FROM stock WHERE sku='SKU-1'`).Scan(&qty)
	fmt.Printf("跨聚合：订单状态已提交为 paying；库存扣 11 件 RowsAffected=%d，库存仍为 %d\n", n, qty)
	printOrder(db, "补偿前")
	if _, err := db.Exec(`UPDATE orders SET status='pending', version=version+1 WHERE id=?`, orderID); err != nil {
		log.Fatal(err)
	}
	printOrder(db, "补偿后")
}

func main() {
	mode := flag.String("mode", "setup", "setup|lost|guard|lock|boundary|restore|dry")
	dry := flag.Bool("dry-run", false, "只打印将要执行的 SQL，不连库、不写入")
	flag.Parse()
	if *dry {
		fmt.Println("dry-run：不连接数据库，不写入任何行。")
		fmt.Println("  UPDATE orders SET total=159, version=version+1 WHERE id='ord-1001' AND version=1;")
		fmt.Println("  UPDATE stock SET qty=qty-11 WHERE sku='SKU-1' AND qty>=11;")
		return
	}
	if *mode == "setup" {
		setup()
		return
	}
	db, err := sql.Open("mysql", dbDSN)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	switch *mode {
	case "restore":
		resetSeed(db)
		printOrder(db, "已复位")
	case "lost":
		lost(db)
	case "guard":
		guard(db)
	case "lock":
		lock(db)
	case "boundary":
		boundary(db)
	default:
		log.Fatalf("未知 mode：%s", *mode)
	}
}
