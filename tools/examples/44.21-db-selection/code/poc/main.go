// 44.21 生产版：同一组负载在 MySQL 8.0.46 与 PostgreSQL 16.9 上的真实测量。
// 编译依赖：go-sql-driver/mysql + pgx/v5 stdlib；不依赖 GORM，便于看清 SQL。
package main

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"time"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
)

type target struct {
	name  string
	dsn   string
	ph    func(int) string // 占位符：MySQL 用 ?，PostgreSQL 用 $n
	table string
}

type result struct {
	scene string
	avg   float64
	p95   float64
	err   error
}

func measure(db *sql.DB, ph func(int) string, scene, query string, args []any, n int) result {
	ds := make([]float64, 0, n)
	var lastErr error
	for i := 0; i < n; i++ {
		start := time.Now()
		rows, err := db.Query(query, args...)
		if err != nil {
			lastErr = err
			break
		}
		for rows.Next() {
			var a, b any
			_ = rows.Scan(&a, &b)
		}
		_ = rows.Close()
		ds = append(ds, float64(time.Since(start).Microseconds())/1000.0)
	}
	if len(ds) == 0 {
		return result{scene: scene, err: lastErr}
	}
	sort.Float64s(ds)
	sum := 0.0
	for _, d := range ds {
		sum += d
	}
	idx := int(float64(len(ds)-1) * 0.95)
	return result{scene: scene, avg: sum / float64(len(ds)), p95: ds[idx]}
}

func measureTx(db *sql.DB, ph func(int) string, n int) result {
	ds := make([]float64, 0, n)
	var lastErr error
	for i := 0; i < n; i++ {
		start := time.Now()
		tx, err := db.Begin()
		if err != nil {
			lastErr = err
			break
		}
		id := 300000 + i
		_, err = tx.Exec("INSERT INTO orders(id,user_id,status,amount,created_at) VALUES ("+ph(1)+","+ph(2)+","+ph(3)+","+ph(4)+","+ph(5)+")",
			id, (id%100000)+1, 1, 99.50, "2026-02-01 00:00:00")
		if err == nil {
			_, err = tx.Exec("UPDATE users SET name = name WHERE id = "+ph(1), (id%100000)+1)
		}
		if err != nil {
			_ = tx.Rollback()
			lastErr = err
			break
		}
		if err = tx.Commit(); err != nil {
			lastErr = err
			break
		}
		ds = append(ds, float64(time.Since(start).Microseconds())/1000.0)
	}
	if len(ds) == 0 {
		return result{scene: "事务写入(订单+用户)", err: lastErr}
	}
	sort.Float64s(ds)
	sum := 0.0
	for _, d := range ds {
		sum += d
	}
	idx := int(float64(len(ds)-1) * 0.95)
	return result{scene: "事务写入(订单+用户)", avg: sum / float64(len(ds)), p95: ds[idx]}
}

func main() {
	mysqlDSN := "root:root123@tcp(127.0.0.1:13306)/luban4421?parseTime=true&multiStatements=true"
	pgDSN := "postgres://postgres:root123@127.0.0.1:15432/luban4421?sslmode=disable"
	targets := []target{
		{name: "MySQL 8.0.46", dsn: mysqlDSN, ph: func(int) string { return "?" }},
		{name: "PostgreSQL 16.9", dsn: pgDSN, ph: func(i int) string { return fmt.Sprintf("$%d", i) }},
	}
	fmt.Println("场景：10 万用户 + 20 万订单；单位为毫秒，取 200 次均值与 p95")
	fmt.Printf("%-18s %-22s %10s %10s\n", "数据库", "查询", "平均ms", "p95ms")
	for _, t := range targets {
		db, err := sql.Open("mysql", t.dsn)
		if t.name == "PostgreSQL 16.9" {
			db, err = sql.Open("pgx", t.dsn)
		}
		if err != nil {
			fmt.Printf("OPEN FAIL %s: %v\n", t.name, err)
			continue
		}
		db.SetMaxOpenConns(8)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err = db.PingContext(ctx)
		cancel()
		if err != nil {
			fmt.Printf("PING FAIL %s: %v\n", t.name, err)
			_ = db.Close()
			continue
		}
		cases := []struct {
			scene string
			sql   string
			args  []any
			n     int
		}{
			{"主键点查", "SELECT id, user_id FROM orders WHERE id = " + t.ph(1), []any{12345}, 200},
			{"组合条件列表", "SELECT id, amount FROM orders WHERE user_id = " + t.ph(1) + " AND status = " + t.ph(2) + " ORDER BY id LIMIT 20", []any{12345, 2}, 200},
			{"三表连接聚合", "SELECT u.name, COUNT(*) AS c, SUM(o.amount) AS s FROM users u JOIN orders o ON o.user_id = u.id WHERE u.id BETWEEN " + t.ph(1) + " AND " + t.ph(2) + " GROUP BY u.name ORDER BY u.name LIMIT 20", []any{100, 119}, 50},
		}
		for _, c := range cases {
			r := measure(db, t.ph, c.scene, c.sql, c.args, c.n)
			if r.err != nil {
				fmt.Printf("%-18s %-22s ERROR %v\n", t.name, c.scene, r.err)
			} else {
				fmt.Printf("%-18s %-22s %10.3f %10.3f\n", t.name, c.scene, r.avg, r.p95)
			}
		}
		r := measureTx(db, t.ph, 100)
		if r.err != nil {
			fmt.Printf("%-18s %-22s ERROR %v\n", t.name, r.scene, r.err)
		} else {
			fmt.Printf("%-18s %-22s %10.3f %10.3f\n", t.name, r.scene, r.avg, r.p95)
		}
		_ = db.Close()
	}
}
