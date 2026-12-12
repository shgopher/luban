// 44.7 生产版延迟测量：同一业务查询的两种写法，各跑 100 次，输出 p50/p99。
// 运行：go run bench.go（DSN 可用 MYSQL_DSN 覆盖）
package main

import (
	"database/sql"
	"fmt"
	"os"
	"sort"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

type result struct {
	label   string
	latency []time.Duration
	ids     string
	count   int
	rows    int
}

func bench(db *sql.DB, label, query string, n int) result {
	r := result{label: label, latency: make([]time.Duration, 0, n)}
	for i := 0; i < n; i++ {
		start := time.Now()
		rows, err := db.Query(query)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s query failed: %v\n", label, err)
			os.Exit(1)
		}
		cnt, first := 0, ""
		for rows.Next() {
			var id int64
			var userID int
			var status, created string
			var amount float64
			if err := rows.Scan(&id, &userID, &status, &amount, &created); err != nil {
				fmt.Fprintf(os.Stderr, "%s scan failed: %v\n", label, err)
				os.Exit(1)
			}
			if cnt == 0 {
				first = fmt.Sprintf("%d", id)
			}
			cnt++
		}
		rows.Close()
		r.latency = append(r.latency, time.Since(start))
		r.count, r.ids = cnt, first
	}
	sort.Slice(r.latency, func(i, j int) bool { return r.latency[i] < r.latency[j] })
	return r
}

func pct(sorted []time.Duration, p float64) time.Duration {
	return sorted[int(p*float64(len(sorted)-1))]
}

func main() {
	dsn := os.Getenv("MYSQL_DSN")
	if dsn == "" {
		dsn = "root:<密码>@tcp(127.0.0.1:13347)/luban447?parseTime=true&timeout=5s"
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		panic(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	table := os.Getenv("TABLE")
	if table == "" {
		table = "orders"
	}
	slow := "SELECT id,user_id,status,amount,created_at FROM " + table + " " +
		"WHERE DATE(created_at)='2026-12-01' ORDER BY created_at DESC, id DESC LIMIT 20"
	fast := "SELECT id,user_id,status,amount,created_at FROM " + table + " " +
		"WHERE created_at >= '2026-12-01' AND created_at < '2026-12-02' " +
		"ORDER BY created_at DESC, id DESC LIMIT 20"

	fmt.Printf("query: %s，按 2026-12-01 筛选，按 created_at DESC, id DESC 取 20 行\n", table)
	for _, r := range []result{
		bench(db, "DATE(created_at)", slow, 100),
		bench(db, "range+cover", fast, 100),
	} {
		fmt.Printf("%-18s runs=100 returned=%d first_id=%s p50=%.2fms p99=%.2fms max=%.2fms\n",
			r.label, r.count, r.ids,
			float64(pct(r.latency, 0.50).Microseconds())/1000,
			float64(pct(r.latency, 0.99).Microseconds())/1000,
			float64(r.latency[len(r.latency)-1].Microseconds())/1000)
	}
}
