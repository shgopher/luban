// 32.3 生产版：真 SQLite（modernc.org/sqlite，纯 Go、无需 cgo），5000 单 / 500 买家。
// 演示读侧 N+1 与一次批量 JOIN 的差距；
//
//	-rtt      给每次查询加固定网络往返，把「5000×0.2ms≈1000ms」变成可复跑命令；
//	-deadline 设一个查询预算，超过就打 DEADLINE_EXCEEDED（第一条失败路径）；
//	-page N   只取 N 行订单、每行补查 4 个字段，复现「分页 20 条也是 N+1」（第二条失败路径）。
//
// 程序只建内存库自己的表，不写文件、不删任何东西。
package main

import (
	"database/sql"
	"flag"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
)

const (
	orderCount = 5000
	buyerCount = 500
)

func main() {
	rtt := flag.Duration("rtt", 0, "每次查询额外等待的网络往返，如 200us")
	deadline := flag.Duration("deadline", 0, "查询预算，超过打 DEADLINE_EXCEEDED，如 500ms")
	page := flag.Int("page", 0, "只取前 N 行订单、每行补查 4 个字段，复现分页 N+1")
	flag.Parse()
	globalDeadline = *deadline

	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		panic(err)
	}
	db.SetMaxOpenConns(1) // 内存库只有一份连接，保证可见性
	defer db.Close()

	mustExec(db, `CREATE TABLE buyer (id INTEGER PRIMARY KEY, name TEXT, city TEXT, level TEXT, status TEXT)`)
	mustExec(db, `CREATE TABLE orders (id TEXT PRIMARY KEY, buyer_id INTEGER, amount INTEGER)`)

	tx, err := db.Begin()
	if err != nil {
		panic(err)
	}
	for i := 0; i < buyerCount; i++ {
		if _, err := tx.Exec(`INSERT INTO buyer(id,name,city,level,status) VALUES(?,?,?,?,?)`,
			i, fmt.Sprintf("buyer-%d", i), fmt.Sprintf("city-%d", i%20),
			fmt.Sprintf("L%d", i%5), fmt.Sprintf("s%d", i%3)); err != nil {
			panic(err)
		}
	}
	for i := 0; i < orderCount; i++ {
		if _, err := tx.Exec(`INSERT INTO orders(id,buyer_id,amount) VALUES(?,?,?)`,
			fmt.Sprintf("o%05d", i), i%buyerCount, 100+i); err != nil {
			panic(err)
		}
	}
	if err := tx.Commit(); err != nil {
		panic(err)
	}
	fmt.Printf("库：SQLite（内存库，modernc.org/sqlite），%d 单 / %d 买家\n", orderCount, buyerCount)
	fmt.Printf("参数：--rtt=%v  --deadline=%v  --page=%d\n", *rtt, *deadline, *page)

	// 做法 A：N+1 —— 一次列表查询取回订单（含 buyer_id），再逐行补查。
	type row struct {
		id      string
		buyerID int
	}
	if *page > 0 {
		runPageN1(db, *page, *rtt)
	} else {
		runFullN1(db, *rtt)
	}

	// 做法 B：批量 —— 一条 JOIN 把字段打平，一次取回；作为对照组。
	t1 := time.Now()
	rows2, err := db.Query(`SELECT o.id, b.name, o.amount
		FROM orders o JOIN buyer b ON b.id = o.buyer_id
		ORDER BY o.id`)
	if err != nil {
		panic(err)
	}
	got := 0
	for rows2.Next() {
		var id, name string
		var amount int
		if err := rows2.Scan(&id, &name, &amount); err != nil {
			panic(err)
		}
		got++
	}
	rows2.Close()
	if *rtt > 0 {
		time.Sleep(*rtt)
	}
	batchElapsed := time.Since(t1)
	fmt.Printf("批量 JOIN：1 条 SQL，取回 %d 行，耗时 %v\n", got, batchElapsed)
	printDeadline("批量 JOIN", batchElapsed, *deadline)
}

// 全量 N+1：列表 1 条 + 每单 1 条补查买家。
func runFullN1(db *sql.DB, rtt time.Duration) {
	type row struct {
		id      string
		buyerID int
	}
	var list []row
	t0 := time.Now()
	rows, err := db.Query(`SELECT id, buyer_id FROM orders ORDER BY id`)
	if err != nil {
		panic(err)
	}
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.buyerID); err != nil {
			panic(err)
		}
		list = append(list, r)
	}
	rows.Close()
	if rtt > 0 {
		time.Sleep(rtt)
	}

	stmt, err := db.Prepare(`SELECT name FROM buyer WHERE id = ?`)
	if err != nil {
		panic(err)
	}
	for _, r := range list {
		var name string
		if err := stmt.QueryRow(r.buyerID).Scan(&name); err != nil {
			panic(err)
		}
		if rtt > 0 {
			time.Sleep(rtt)
		}
	}
	stmt.Close()
	elapsed := time.Since(t0)
	fmt.Printf("N+1：约 %d 条 SQL（列表 1 + 每单 1），耗时 %v\n", 1+len(list), elapsed)
	printDeadline("N+1", elapsed, globalDeadline)
}

// 分页 N+1：只取 page 行，每行补查 name/city/level/status 四个字段。
func runPageN1(db *sql.DB, page int, rtt time.Duration) {
	t0 := time.Now()
	rows, err := db.Query(`SELECT id, buyer_id FROM orders ORDER BY id LIMIT ?`, page)
	if err != nil {
		panic(err)
	}
	type row struct {
		id      string
		buyerID int
	}
	var list []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.buyerID); err != nil {
			panic(err)
		}
		list = append(list, r)
	}
	rows.Close()
	if rtt > 0 {
		time.Sleep(rtt)
	}

	stmt, err := db.Prepare(`SELECT name, city, level, status FROM buyer WHERE id = ?`)
	if err != nil {
		panic(err)
	}
	for _, r := range list {
		var name, city, level, status string
		if err := stmt.QueryRow(r.buyerID).Scan(&name, &city, &level, &status); err != nil {
			panic(err)
		}
		// 模拟四个独立接口各补一次：这里同一条 SQL 被发 4 次。
		for k := 0; k < 3; k++ {
			if err := stmt.QueryRow(r.buyerID).Scan(&name, &city, &level, &status); err != nil {
				panic(err)
			}
			if rtt > 0 {
				time.Sleep(rtt)
			}
		}
		if rtt > 0 {
			time.Sleep(rtt)
		}
	}
	stmt.Close()
	elapsed := time.Since(t0)
	fmt.Printf("分页 %d 行 N+1：约 %d 条 SQL（列表 1 + 每行 4），耗时 %v\n", page, 1+4*len(list), elapsed)
	printDeadline("分页 N+1", elapsed, globalDeadline)
}

// globalDeadline 由 main 在调用前设置；用包级变量避免在两个跑法里重复传参。
var globalDeadline time.Duration

func printDeadline(what string, elapsed, deadline time.Duration) {
	if deadline > 0 {
		if elapsed > deadline {
			fmt.Printf("  %s：DEADLINE_EXCEEDED（%v > 预算 %v）\n", what, elapsed, deadline)
		} else {
			fmt.Printf("  %s：OK（%v ≤ 预算 %v）\n", what, elapsed, deadline)
		}
	}
}

func mustExec(db *sql.DB, q string) {
	if _, err := db.Exec(q); err != nil {
		panic(err)
	}
}
