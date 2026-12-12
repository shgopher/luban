// 44.22 计数系统 · 生产版演示
// 真实组件：MySQL 8.0.46 + Redis 7.4，Go 1.24 + go-sql-driver/mysql v1.9.3
// 四个子命令：mvcc / exact / batch / redis
package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"os"
	"strconv"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

var (
	dsn       = flag.String("dsn", "root:Lb4422Root@tcp(127.0.0.1:13322)/cntlab", "MySQL DSN")
	redisAddr = flag.String("redis", "127.0.0.1:16379", "Redis host:port (提示用)")
)

func mustDB() *sql.DB {
	db, err := sql.Open("mysql", *dsn)
	if err != nil {
		panic(err)
	}
	db.SetMaxOpenConns(10)
	if err := db.Ping(); err != nil {
		panic(err)
	}
	return db
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}

func execSQL(ctx context.Context, db *sql.DB, q string, args ...any) {
	_, err := db.ExecContext(ctx, q, args...)
	check(err)
}

// mvcc：三个会话各自看到的行数不一样，证明 InnoDB 不能 O(1) 返回总数
func cmdMVCC() {
	db := mustDB()
	defer db.Close()
	ctx := context.Background()

	// 清掉上一次实验留下的 id
	execSQL(ctx, db, "DELETE FROM t_order WHERE id>=900000")

	var base int
	check(db.QueryRowContext(ctx, "SELECT COUNT(*) FROM t_order").Scan(&base))
	fmt.Printf("基线：t_order 有 %d 行\n", base)

	// 会话 A：开启事务、先查一次，建立一个"读视图"
	txA, err := db.BeginTx(ctx, nil)
	check(err)
	defer txA.Rollback()
	var a1 int
	check(txA.QueryRowContext(ctx, "SELECT COUNT(*) FROM t_order").Scan(&a1))
	fmt.Printf("会话 A：BEGIN 后第一次 COUNT(*) = %d（视图停在插入前）\n", a1)

	// 会话 B：另一个事务，插入一行但还没提交
	txB, err := db.BeginTx(ctx, nil)
	check(err)
	_, err = txB.ExecContext(ctx, "INSERT INTO t_order(id,uid,amount,created_at) VALUES (?,?,?,NOW())", 900001, 1, 1)
	check(err)
	var b1 int
	check(txB.QueryRowContext(ctx, "SELECT COUNT(*) FROM t_order").Scan(&b1))
	fmt.Printf("会话 B：BEGIN 后插入一行，自己查 COUNT(*) = %d（自己的插入可见）\n", b1)
	check(txB.Commit())
	fmt.Println("会话 B：COMMIT（插入已提交）")

	// 会话 A 在同一事务里再查
	var a2 int
	check(txA.QueryRowContext(ctx, "SELECT COUNT(*) FROM t_order").Scan(&a2))
	fmt.Printf("会话 A：B 提交后，同一事务再查 COUNT(*) = %d（RR 下视图不变）\n", a2)

	// 新会话 C：能看到已提交的行
	var c int
	check(db.QueryRowContext(ctx, "SELECT COUNT(*) FROM t_order").Scan(&c))
	fmt.Printf("会话 C：新查询 COUNT(*) = %d（看到已提交的行）\n", c)
	check(txA.Rollback())
	fmt.Println()
	fmt.Println("结论：同一张表，A 看不到 B 的插入、C 看得到——'总数'取决于谁在问。")
	fmt.Println("InnoDB 无法存一个全局总数给所有人用，这就是 COUNT(*) 必须逐行读的根因。")
}

// exact：精确计数表——计数行与业务行同事务
func cmdExact() {
	db := mustDB()
	defer db.Close()
	ctx := context.Background()

	execSQL(ctx, db, "CREATE TABLE IF NOT EXISTS t_counter(biz_key VARCHAR(64) PRIMARY KEY, cnt BIGINT NOT NULL DEFAULT 0)")
	execSQL(ctx, db, "DELETE FROM t_counter WHERE biz_key='order:total'")
	execSQL(ctx, db, "DELETE FROM t_order WHERE id>=900000")

	var c0 int
	check(db.QueryRowContext(ctx, "SELECT COUNT(*) FROM t_order").Scan(&c0))
	execSQL(ctx, db, "INSERT INTO t_counter(biz_key,cnt) VALUES('order:total',?)", c0)

	// 正确做法：业务行 + 计数行在同一事务
	tx, err := db.BeginTx(ctx, nil)
	check(err)
	_, err = tx.ExecContext(ctx, "INSERT INTO t_order(id,uid,amount,created_at) VALUES(?,?,?,NOW())", 910001, 2, 99)
	check(err)
	_, err = tx.ExecContext(ctx, "UPDATE t_counter SET cnt=cnt+1 WHERE biz_key='order:total'")
	check(err)
	check(tx.Commit())

	var orderCnt, counter int
	check(db.QueryRowContext(ctx, "SELECT COUNT(*) FROM t_order").Scan(&orderCnt))
	check(db.QueryRowContext(ctx, "SELECT cnt FROM t_counter WHERE biz_key='order:total'").Scan(&counter))
	fmt.Printf("同事务：t_order 有 %d 行，t_counter.cnt=%d，一致=%v\n", orderCnt, counter, orderCnt == counter)

	// 反例：回滚只回滚一半（跨事务更新计数）
	tx2, err := db.BeginTx(ctx, nil)
	check(err)
	_, err = tx2.ExecContext(ctx, "INSERT INTO t_order(id,uid,amount,created_at) VALUES(?,?,?,NOW())", 910002, 2, 88)
	check(err)
	check(tx2.Rollback())
	execSQL(ctx, db, "UPDATE t_counter SET cnt=cnt+1 WHERE biz_key='order:total'") // 计数落在事务外
	check(db.QueryRowContext(ctx, "SELECT COUNT(*) FROM t_order").Scan(&orderCnt))
	check(db.QueryRowContext(ctx, "SELECT cnt FROM t_counter WHERE biz_key='order:total'").Scan(&counter))
	fmt.Printf("跨事务：t_order 有 %d 行，t_counter.cnt=%d，一致=%v（计数多算 1）\n", orderCnt, counter, orderCnt == counter)
}

// batch：合批把写次数降下来（本地 CPU 演示）
func cmdBatch() {
	const (
		keys   = 20
		events = 1000000
		window = 500
	)
	// ① 逐条写
	t0 := time.Now()
	cnt1 := make([]int64, keys)
	for e := 0; e < events; e++ {
		cnt1[e%keys]++
	}
	naive := time.Since(t0)

	// ② 合批写：每 500 个事件把窗口内的增量一次性落一次
	t0 = time.Now()
	cnt2 := make([]int64, keys)
	buf := make(map[int]int, keys)
	writes, inwin := 0, 0
	for e := 0; e < events; e++ {
		k := e % keys
		buf[k]++
		inwin++
		if inwin == window {
			for kk, v := range buf {
				cnt2[kk] += int64(v)
			}
			writes += len(buf)
			for kk := range buf {
				delete(buf, kk)
			}
			inwin = 0
		}
	}
	for kk, v := range buf {
		cnt2[kk] += int64(v)
		writes++
	}
	batch := time.Since(t0)

	same := true
	for i := range cnt1 {
		if cnt1[i] != cnt2[i] {
			same = false
		}
	}
	fmt.Printf("逐条写：%10s 次写   本地耗时 %7.2f ms\n", comma(events), float64(naive.Microseconds())/1000)
	fmt.Printf("合批写：%10s 次写   本地耗时 %7.2f ms  （每 %d 个事件落一次）\n", comma(writes), float64(batch.Microseconds())/1000, window)
	fmt.Printf("写次数降低 %.0f 倍；结果一致 %v\n", float64(events)/float64(writes), same)
	fmt.Println("注意：本地 CPU 时间可能变长——合批买的是网络往返削减（RTT×次数），不是 CPU。")
}

func comma(n int) string {
	s := strconv.Itoa(n)
	if len(s) <= 3 {
		return s
	}
	out := ""
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			out += ","
		}
		out += string(c)
	}
	return out
}

func cmdRedis() {
	fmt.Printf("Redis 内存实测请用 redis-cli，见 README（地址 %s）\n", *redisAddr)
}

func main() {
	flag.Parse()
	if len(os.Args) < 2 {
		fmt.Println("用法：main [-dsn ...] [-redis ...] <mvcc|exact|batch|redis>")
		os.Exit(2)
	}
	cmd := os.Args[len(os.Args)-1]
	switch cmd {
	case "mvcc":
		cmdMVCC()
	case "exact":
		cmdExact()
	case "batch":
		cmdBatch()
	case "redis":
		cmdRedis()
	default:
		fmt.Println("未知子命令：" + cmd)
		os.Exit(2)
	}
}
