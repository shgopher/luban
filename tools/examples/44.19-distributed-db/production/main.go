// 生产版客户端：同一份 Go 代码用两种驱动连真实 TiDB / CockroachDB。
// 用法：go run . -mode tidb -dsn 'root@tcp(127.0.0.1:14004)/test'
//      go run . -mode crdb -dsn 'postgresql://root@127.0.0.1:26270/defaultdb?sslmode=disable'
package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
	pq "github.com/lib/pq"
)

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "FATAL:", err)
		os.Exit(1)
	}
}

func pqCode(err error) (string, bool) {
	var pe *pq.Error
	if errors.As(err, &pe) {
		return string(pe.Code), true
	}
	return "", false
}

func main() {
	mode := flag.String("mode", "tidb", "tidb or crdb")
	dsn := flag.String("dsn", "", "database DSN")
	flag.Parse()

	driver := "mysql"
	if *mode == "crdb" {
		driver = "postgres"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	db, err := sql.Open(driver, *dsn)
	must(err)
	defer db.Close()
	db.SetMaxOpenConns(4)
	must(db.PingContext(ctx))
	fmt.Println("[1] 连接成功，driver =", driver)

	var version string
	must(db.QueryRowContext(ctx, "SELECT VERSION()").Scan(&version))
	fmt.Println("[2] VERSION() =", version)

	if *mode == "tidb" {
		tidbLab(ctx, db)
	} else {
		crdbLab(ctx, db)
	}
}

func tidbLab(ctx context.Context, db *sql.DB) {
	// TSO 按事务分配：必须在 BEGIN 里取，ROLLBACK 后变量还在。
	tx, err := db.BeginTx(ctx, nil)
	must(err)
	_, err = tx.ExecContext(ctx, "SET @ts := @@tidb_current_ts")
	must(err)
	must(tx.Rollback())
	var ts int64
	var physical string
	var logical int
	must(db.QueryRowContext(ctx, "SELECT @ts, TIDB_PARSE_TSO(@ts), TIDB_PARSE_TSO_LOGICAL(@ts)").Scan(&ts, &physical, &logical))
	fmt.Printf("[3] TSO=%d  物理时间=%s  逻辑计数=%d\n", ts, physical, logical)

	_, err = db.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS luban4419_demo (id INT PRIMARY KEY, n INT)")
	must(err)
	_, err = db.ExecContext(ctx, "INSERT IGNORE INTO luban4419_demo VALUES (1, 0)")
	must(err)
	_, err = db.ExecContext(ctx, "UPDATE luban4419_demo SET n=0 WHERE id=1") // 每次重跑同一组输入
	must(err)

	// 两个独立连接 + 乐观事务：都读到 0，都写 1，后提交者撞写冲突。
	c1, err := db.Conn(ctx)
	must(err)
	defer c1.Close()
	c2, err := db.Conn(ctx)
	must(err)
	defer c2.Close()
	_, err = c1.ExecContext(ctx, "SET tidb_txn_mode = 'optimistic'")
	must(err)
	_, err = c2.ExecContext(ctx, "SET tidb_txn_mode = 'optimistic'")
	must(err)

	t1, err := c1.BeginTx(ctx, nil)
	must(err)
	t2, err := c2.BeginTx(ctx, nil)
	must(err)
	var n1, n2 int
	must(t1.QueryRowContext(ctx, "SELECT n FROM luban4419_demo WHERE id=1").Scan(&n1))
	must(t2.QueryRowContext(ctx, "SELECT n FROM luban4419_demo WHERE id=1").Scan(&n2))
	fmt.Printf("[4] 两个事务都读到 n=%d / %d\n", n1, n2)
	_, err = t1.ExecContext(ctx, "UPDATE luban4419_demo SET n=? WHERE id=1", n1+1)
	must(err)
	must(t1.Commit())
	_, err = t2.ExecContext(ctx, "UPDATE luban4419_demo SET n=? WHERE id=1", n2+1)
	must(err)
	err = t2.Commit()
	if err != nil {
		fmt.Println("[5] 后提交者收到：", err)
		fmt.Println("    错误码：", stateOf(err))
	} else {
		fmt.Println("[5] 未复现冲突（本机单进程 unistore 的行为可能不同）")
	}
	var final int
	must(db.QueryRowContext(ctx, "SELECT n FROM luban4419_demo WHERE id=1").Scan(&final))
	fmt.Println("[6] 最终 n =", final)
}

func crdbLab(ctx context.Context, db *sql.DB) {
	_, err := db.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS luban4419_demo (id INT PRIMARY KEY, n INT)")
	must(err)
	_, err = db.ExecContext(ctx, "INSERT INTO luban4419_demo VALUES (1, 0) ON CONFLICT (id) DO UPDATE SET n=0") // 每次重跑同一组输入
	must(err)

	tx1, err := db.BeginTx(ctx, nil)
	must(err)
	tx2, err := db.BeginTx(ctx, nil)
	must(err)
	var n1, n2 int
	must(tx1.QueryRowContext(ctx, "SELECT n FROM luban4419_demo WHERE id=1").Scan(&n1))
	must(tx2.QueryRowContext(ctx, "SELECT n FROM luban4419_demo WHERE id=1").Scan(&n2))
	fmt.Printf("[3] 两个事务都读到 n=%d / %d\n", n1, n2)
	_, err = tx1.ExecContext(ctx, "UPDATE luban4419_demo SET n=$1 WHERE id=1", n1+1)
	must(err)
	must(tx1.Commit())
	_, err = tx2.ExecContext(ctx, "UPDATE luban4419_demo SET n=$1 WHERE id=1", n2+1)
	if err == nil {
		err = tx2.Commit()
	}
	if err != nil {
		fmt.Println("[4] 后提交者收到：", err)
		if code, ok := pqCode(err); ok {
			fmt.Println("    SQLSTATE =", code)
		}
	} else {
		fmt.Println("[4] 未复现串行化冲突，继续观测重试")
	}

	// 正确写法：遇到 40001 就整事务重来，而不是只重发最后一条 UPDATE。
	for attempt := 1; attempt <= 5; attempt++ {
		tx, e := db.BeginTx(ctx, nil)
		must(e)
		var n int
		must(tx.QueryRowContext(ctx, "SELECT n FROM luban4419_demo WHERE id=1").Scan(&n))
		_, e = tx.ExecContext(ctx, "UPDATE luban4419_demo SET n=$1 WHERE id=1", n+1)
		if e == nil {
			e = tx.Commit()
		}
		if e == nil {
			fmt.Printf("[5] 第 %d 次尝试提交成功\n", attempt)
			break
		}
		_ = tx.Rollback()
		fmt.Printf("[5] 第 %d 次尝试失败：%v\n", attempt, e)
	}
	var final int
	must(db.QueryRowContext(ctx, "SELECT n FROM luban4419_demo WHERE id=1").Scan(&final))
	fmt.Println("[6] 最终 n =", final)
}

func stateOf(err error) string {
	s := err.Error()
	if i := strings.Index(s, "Error "); i >= 0 {
		rest := s[i+6:]
		j := 0
		for j < len(rest) && rest[j] >= '0' && rest[j] <= '9' {
			j++
		}
		return rest[:j]
	}
	return "unknown"
}
