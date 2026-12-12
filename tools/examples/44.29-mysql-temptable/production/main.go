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

func mustExec(_ sql.Result, err error) {
	must(err)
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

	mustExec(conn.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS t4429_join_base(
		id int primary key, b int, note varchar(20)) ENGINE=InnoDB`))
	mustExec(conn.ExecContext(ctx, `INSERT IGNORE INTO t4429_join_base VALUES
		(1,10,'alpha'),(2,20,'beta'),(3,10,'gamma'),(4,30,'delta')`))

	mustExec(conn.ExecContext(ctx, `CREATE TEMPORARY TABLE t4429_join_tmp(
		b int, k varchar(20), KEY(b)) ENGINE=MEMORY`))
	mustExec(conn.ExecContext(ctx, `INSERT INTO t4429_join_tmp VALUES (10,'hot'),(20,'warm')`))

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
	// 8.0.46 上 max_heap_table_size 会被抬到最小 16384，写 1024 也回读 16384。
	mustExec(conn.ExecContext(ctx, "SET SESSION max_heap_table_size=16384"))
	fullTable := fmt.Sprintf("t4429_mem_full_%d", connID)
	mustExec(conn.ExecContext(ctx, "CREATE TABLE "+fullTable+"(s char(200)) ENGINE=Memory"))
	_, err = conn.ExecContext(ctx, `INSERT INTO `+fullTable+`(s)
		WITH RECURSIVE seq(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM seq WHERE n<30)
		SELECT REPEAT('x',200) FROM seq`)
	fmt.Printf("mem_full_error=%v\n", err)

	// 另一条连接看不见这张临时表。
	other, err := db.Conn(ctx)
	must(err)
	defer other.Close()
	var name string
	err = other.QueryRowContext(ctx, "SHOW TABLES LIKE 't4429_join_tmp'").Scan(&name)
	if err == sql.ErrNoRows {
		fmt.Println("other_connection_sees_tmp=false")
	} else {
		must(err)
		fmt.Printf("other_connection_sees_tmp=true (%s)\n", name)
	}
	_, err = other.QueryContext(ctx, "SELECT * FROM d4429.t4429_join_tmp")
	fmt.Printf("other_connection_select_error=%v\n", err)
}
