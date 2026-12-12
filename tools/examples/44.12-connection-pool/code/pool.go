// 生产版：真实 database/sql + go-sql-driver/mysql 连接池实验。
// 编译：go build -o pool pool.go
// 用法：./pool <mode> [参数]
//   setup                       建库建表灌数（幂等）
//   connect-cost [n]            不池化 vs 池化，串行 n 次建连/查询耗时
//   sweep                       同一并发、不同池大小的等待与超时
//   stale <bad|fixed>           失效连接观察（MySQL wait_timeout=8）
//   exhausted                   池大小 2、并发 8，复现等待超时
//   leak                        借出不归还，复现连接泄漏耗尽
package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

const dsn = "root:Luban4412Pass@tcp(127.0.0.1:13350)/poollab?parseTime=true&timeout=3s&interpolateParams=true"

// 建库前先连到 mysql 默认库（不带 poollab）
const dsnNoDB = "root:Luban4412Pass@tcp(127.0.0.1:13350)/?parseTime=true&timeout=3s"

// 普通用户（无 SUPER 特权），用于复现 Too many connections
const dsnUser = "pooluser:PoolUser4412@tcp(127.0.0.1:13350)/poollab?parseTime=true&timeout=3s"

func open() *sql.DB {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		panic(err)
	}
	if err := db.Ping(); err != nil {
		panic(err)
	}
	return db
}

func atoi(s string, def int) int {
	if s == "" {
		return def
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		panic(err)
	}
	return v
}

func arg(i int, def string) string {
	if len(os.Args) > i {
		return os.Args[i]
	}
	return def
}

func openDSN(d string) *sql.DB {
	db, err := sql.Open("mysql", d)
	if err != nil {
		panic(err)
	}
	if err := db.Ping(); err != nil {
		panic(err)
	}
	return db
}

func setup() {
	db := openDSN(dsnNoDB)
	defer db.Close()
	stmts := []string{
		"CREATE DATABASE IF NOT EXISTS poollab",
		"USE poollab",
		"CREATE TABLE IF NOT EXISTS t_order (id BIGINT PRIMARY KEY AUTO_INCREMENT, user_id INT NOT NULL, amount INT NOT NULL, created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP)",
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			panic(fmt.Sprintf("%s -> %v", s, err))
		}
	}
	var cnt int
	if err := db.QueryRow("SELECT COUNT(*) FROM t_order").Scan(&cnt); err != nil {
		panic(err)
	}
	if cnt == 0 {
		for i := 1; i <= 1000; i++ {
			if _, err := db.Exec("INSERT INTO t_order(user_id,amount) VALUES(?,?)", i%100, i*10); err != nil {
				panic(err)
			}
		}
		if err := db.QueryRow("SELECT COUNT(*) FROM t_order").Scan(&cnt); err != nil {
			panic(err)
		}
	}
	fmt.Printf("setup ok: t_order rows=%d\n", cnt)
}

// 不池化：每次 sql.Open + 查询 + 关闭；池化：一个 *sql.DB 复用
func connectCost() {
	n := atoi(arg(2, "200"), 200)
	t0 := time.Now()
	for i := 0; i < n; i++ {
		db, err := sql.Open("mysql", dsn)
		if err != nil {
			panic(err)
		}
		var one int
		if err := db.QueryRow("SELECT 1").Scan(&one); err != nil {
			panic(err)
		}
		db.Close()
	}
	noPool := time.Since(t0)

	db := open()
	defer db.Close()
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(4)
	t1 := time.Now()
	for i := 0; i < n; i++ {
		var one int
		if err := db.QueryRow("SELECT 1").Scan(&one); err != nil {
			panic(err)
		}
	}
	withPool := time.Since(t1)

	noSingle := float64(noPool.Nanoseconds()) / float64(n) / 1e6
	poolSingle := float64(withPool.Nanoseconds()) / float64(n) / 1e6
	fmt.Printf("n=%d\n", n)
	fmt.Printf("不池化(每次新建连接): 合计 %v  单次 %.3f ms\n", noPool, noSingle)
	fmt.Printf("池化(SetMaxIdleConns=4): 合计 %v  单次 %.3f ms\n", withPool, poolSingle)
	fmt.Printf("比值: %.2fx  每次建连净成本≈%.3f ms\n", float64(noPool)/float64(withPool), noSingle-poolSingle)
}

// 同一并发下，不同 SetMaxOpenConns 的等待与超时
func sweep() {
	fmt.Println("负载：并发 60 个请求，每条 SQL 用 SELECT SLEEP(0.05) 持有连接 50ms，等待上限 500ms")
	fmt.Printf("%-8s %-10s %-12s %-12s %-10s\n", "池大小", "完成", "平均耗时ms", "p95耗时ms", "超时")
	for _, size := range []int{2, 5, 10, 20, 40} {
		db := open()
		db.SetMaxOpenConns(size)
		db.SetMaxIdleConns(size)
		conc := 60
		var ok, timeout, other int64
		var sampleErr string
		durs := make([]float64, conc)
		var wg sync.WaitGroup
		for i := 0; i < conc; i++ {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
				defer cancel()
				t := time.Now()
				var n int
				err := db.QueryRowContext(ctx, "SELECT SLEEP(0.05)").Scan(&n)
				durs[idx] = float64(time.Since(t).Microseconds()) / 1000
				if err == nil {
					atomic.AddInt64(&ok, 1)
				} else if ctx.Err() == context.DeadlineExceeded {
					atomic.AddInt64(&timeout, 1)
				} else {
					atomic.AddInt64(&other, 1)
					if sampleErr == "" {
						sampleErr = err.Error()
					}
				}
			}(i)
		}
		wg.Wait()
		var sum float64
		for _, d := range durs {
			sum += d
		}
		avg := sum / float64(conc)
		sortFloats(durs)
		p95 := durs[int(float64(conc)*0.95)-1]
		fmt.Printf("%-8d %-10d %-12.1f %-12.1f %-10d", size, ok, avg, p95, timeout)
		if other > 0 {
			fmt.Printf("  其他错=%d (%s)", other, sampleErr)
		}
		fmt.Println()
		db.Close()
	}
}

func sortFloats(a []float64) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && a[j] < a[j-1]; j-- {
			a[j], a[j-1] = a[j-1], a[j]
		}
	}
}

// 失效连接：MySQL wait_timeout=8。观察底层连接 ID 是否真的换掉。
func stale(mode string) {
	db := open()
	defer db.Close()
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if mode == "fixed" {
		db.SetConnMaxIdleTime(2 * time.Second) // 空闲 2s 关闭，短于 wait_timeout=8
		db.SetConnMaxLifetime(6 * time.Second)
	}
	var cid1 int
	if err := db.QueryRow("SELECT CONNECTION_ID()").Scan(&cid1); err != nil {
		panic(err)
	}
	fmt.Printf("mode=%s  首次查询 connection_id=%d，空闲等待 9s（超过 wait_timeout=8）...\n", mode, cid1)
	time.Sleep(9 * time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var cid2 int
	err := db.QueryRowContext(ctx, "SELECT CONNECTION_ID()").Scan(&cid2)
	if err != nil {
		fmt.Printf("mode=%s  第二次查询 err=%v\n", mode, err)
		return
	}
	fmt.Printf("mode=%s  第二次查询 connection_id=%d  换连接=%v\n", mode, cid2, cid1 != cid2)
	fmt.Printf("mode=%s  db.Stats(): MaxLifetimeClosed=%d  WaitCount=%d\n", mode, db.Stats().MaxLifetimeClosed, db.Stats().WaitCount)
}

func exhausted() {
	db := open()
	defer db.Close()
	db.SetMaxOpenConns(2)
	db.SetMaxIdleConns(2)
	var ok, deadline int64
	var wg sync.WaitGroup
	start := time.Now()
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
			defer cancel()
			var n int
			err := db.QueryRowContext(ctx, "SELECT SLEEP(0.15)").Scan(&n)
			if err == nil {
				atomic.AddInt64(&ok, 1)
			} else if ctx.Err() == context.DeadlineExceeded {
				atomic.AddInt64(&deadline, 1)
			}
		}(i)
	}
	wg.Wait()
	fmt.Printf("池=2 并发=8 每条 150ms 等待上限 400ms: 完成=%d 超时=%d wall=%v\n",
		ok, deadline, time.Since(start).Round(time.Millisecond))
}

func leak() {
	db := open()
	defer db.Close()
	db.SetMaxOpenConns(2)
	db.SetMaxIdleConns(2)
	fmt.Println("池=2，借出 2 个连接且故意不归还（不调用 Close）")
	rows1, err := db.Query("SELECT id FROM t_order LIMIT 1")
	if err != nil {
		panic(err)
	}
	rows2, err := db.Query("SELECT id FROM t_order LIMIT 1")
	if err != nil {
		panic(err)
	}
	fmt.Println("已借出 2 个连接（rows1/rows2 均未 Close），第 3 次借出等待 500ms：")
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	_, err = db.QueryContext(ctx, "SELECT id FROM t_order LIMIT 1")
	if err != nil {
		fmt.Printf("第 3 次借出 err=%v\n", err)
	} else {
		fmt.Println("第 3 次借出成功（意外）")
	}
	st := db.Stats()
	fmt.Printf("Stats: OpenConnections=%d InUse=%d Idle=%d WaitCount=%d WaitDuration=%v\n",
		st.OpenConnections, st.InUse, st.Idle, st.WaitCount, st.WaitDuration)
	rows1.Close()
	rows2.Close()
	fmt.Print("归还后立刻重试：")
	var one int
	if err := db.QueryRow("SELECT 1").Scan(&one); err != nil {
		fmt.Printf("err=%v\n", err)
	} else {
		fmt.Printf("成功，值=%d\n", one)
	}
}

// 复现数据库侧配额：普通用户开满连接后，新连接报 Error 1040
func quota() {
	db, err := sql.Open("mysql", dsnUser)
	if err != nil {
		panic(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(30) // 应用层允许 30，超过 DB 的普通用户上限
	db.SetMaxIdleConns(30)
	var ok, refused int64
	var sampleErr string
	var wg sync.WaitGroup
	for i := 0; i < 25; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			var n int
			err := db.QueryRowContext(ctx, "SELECT SLEEP(0.5)").Scan(&n)
			if err == nil {
				atomic.AddInt64(&ok, 1)
			} else {
				atomic.AddInt64(&refused, 1)
				if sampleErr == "" {
					sampleErr = err.Error()
				}
			}
		}()
	}
	wg.Wait()
	fmt.Printf("应用池上限=30，并发=25，DB max_connections=10（普通用户 pooluser）\n")
	fmt.Printf("完成=%d 被拒=%d\n", ok, refused)
	fmt.Printf("被拒样本错误：%s\n", sampleErr)
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("need mode")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "setup":
		setup()
	case "connect-cost":
		connectCost()
	case "sweep":
		sweep()
	case "stale":
		stale(arg(2, "bad"))
	case "exhausted":
		exhausted()
	case "leak":
		leak()
	case "quota":
		quota()
	default:
		fmt.Println("unknown mode:", os.Args[1])
		os.Exit(1)
	}
}
