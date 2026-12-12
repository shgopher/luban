// 生产版演示：真实 MySQL 8.0.46 + database/sql。
// 要点：临时表绑定连接，所有语句必须走同一个 *sql.Conn；凭据只从环境读，源码不保存。
package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func main() {
	dsn := os.Getenv("MYSQL4429_DSN")
	if dsn == "" {
		log.Fatal("set MYSQL4429_DSN, e.g. user:pass@tcp(127.0.0.1:3306)/d4429")
	}
	db, err := sql.Open("mysql", dsn)
	must(err)
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	conn, err := db.Conn(ctx) // 整段演示共用这一条连接
	must(err)
	defer conn.Close()

	var version string
	var connID int
	must(conn.QueryRowContext(ctx, "SELECT @@version, CONNECTION_ID()").Scan(&version, &connID))
	fmt.Printf("version=%s connection_id=%d\n", version, connID)

	must(conn.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS t4429_join_base(
		id int primary key, b int, note varchar(20)) ENGINE=InnoDB`))
	must(conn.ExecContext(ctx, `INSERT IGNORE INTO t4429_join_base VALUES
		(1,10,'alpha'),(2,20,'beta'),(3,10,'gamma'),(4,30,'delta')`))

	must(conn.ExecContext(ctx, `CREATE TEMPORARY TABLE t4429_join_tmp(
		b int, k varchar(20), KEY(b)) ENGINE=MEMORY`))
	must(conn.ExecContext(ctx, `INSERT INTO t4429_join_tmp VALUES (10,'hot'),(20,'warm')`))

	rows, err := conn.QueryContext(ctx, `SELECT base.note, tmp.k
		FROM t4429_join_base base JOIN t4429_join_tmp tmp ON base.b=tmp.b
		ORDER BY base.id`)
	must(err)
	fmt.Println("--- same-connection join")
	for rows.Next() {
		var note, k string
		must(rows.Scan(&note, &k))
		fmt.Printf("%s %s\n", note, k)
	}
	must(rows.Close())

	// 失败路径一：同一临时表在一条语句里打开两次。
	_, err = conn.QueryContext(ctx, `SELECT * FROM t4429_join_tmp a
		JOIN t4429_join_tmp b ON a.b=b.b`)
	fmt.Printf("self_join_error=%v\n", err)

	// 失败路径二：用户 Memory 表受 max_heap_table_size 限制。
	must(conn.ExecContext(ctx, "SET SESSION max_heap_table_size=1024"))
	must(conn.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS t4429_mem_full(s char(200)) ENGINE=Memory`))
	_, err = conn.ExecContext(ctx, `INSERT INTO t4429_mem_full(s) VALUES (REPEAT('x',200))`)
	fmt.Printf("mem_full_error=%v\n", err)

	// 另一条连接看不见这张临时表。
	other, err := db.Conn(ctx)
	must(err)
	defer other.Close()
	var shown int
	must(other.QueryRowContext(ctx, "SHOW TABLES LIKE 't4429_join_tmp'").Scan(&shown))
	fmt.Printf("other_connection_sees_tmp=%v\n", shown != 0 || false)
	_, err = other.QueryContext(ctx, "SELECT * FROM d4429.t4429_join_tmp")
	fmt.Printf("other_connection_select_error=%v\n", err)
}
