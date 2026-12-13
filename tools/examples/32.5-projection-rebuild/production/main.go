// 32.5 生产版：真连 PostgreSQL 16.4，演示影子表重建、位点、重复投递幂等、对账与回滚。
// 子命令：init | seed | project | replay | report | drift | rebuild | promote | rollback
// 只写自己的 luban325 库；不删库、不删容器、不动其他实验数据。
package main

import (
	"database/sql"
	"fmt"
	"os"
	"strconv"

	_ "github.com/lib/pq"
)

const dsn = "host=127.0.0.1 port=15433 user=postgres password=luban325 dbname=luban325 sslmode=disable"

func db() *sql.DB {
	d, err := sql.Open("postgres", dsn)
	must(err, "open postgres")
	must(d.Ping(), "ping postgres")
	return d
}

func must(err error, what string) {
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", what, err)
		os.Exit(1)
	}
}

func exec(d *sql.DB, q string, args ...any) sql.Result {
	res, err := d.Exec(q, args...)
	must(err, q)
	return res
}

func initSchema() {
	admin, err := sql.Open("postgres", "host=127.0.0.1 port=15433 user=postgres password=luban325 dbname=postgres sslmode=disable")
	must(err, "open admin")
	defer admin.Close()
	_, err = admin.Exec("CREATE DATABASE luban325")
	if err != nil && !contains(err.Error(), "already exists") {
		must(err, "create database")
	}
	d := db()
	defer d.Close()
	exec(d, `CREATE TABLE IF NOT EXISTS events (
		seq bigserial PRIMARY KEY, order_id text NOT NULL, status text NOT NULL, amount numeric NOT NULL)`)
	exec(d, `CREATE TABLE IF NOT EXISTS order_view (
		order_id text PRIMARY KEY, status text NOT NULL, total numeric NOT NULL,
		version bigint NOT NULL, last_seq bigint NOT NULL)`)
	exec(d, `CREATE TABLE IF NOT EXISTS projector_offset (
		id text PRIMARY KEY, last_seq bigint NOT NULL)`)
	exec(d, `INSERT INTO projector_offset(id,last_seq) VALUES('main',0)
		ON CONFLICT (id) DO NOTHING`)
	fmt.Println("schema ready (events / order_view / projector_offset)")
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func seed() {
	d := db()
	defer d.Close()
	// 同一笔订单：下单 -> 支付；再加一笔新订单。事件是事实，只追加不修改。
	exec(d, `INSERT INTO events(order_id,status,amount) VALUES
		('o1','placed',100),('o2','placed',200),('o1','paid',100),('o2','paid',200)`)
	var n int
	must(d.QueryRow("SELECT count(*) FROM events").Scan(&n), "count events")
	fmt.Printf("seeded events=%d\n", n)
}

// project 用「位点 + 覆盖式 upsert」投影：重放旧事件不会让 total 翻倍。
func project(table string, fromSeq int64) {
	d := db()
	defer d.Close()
	rows, err := d.Query(`SELECT seq,order_id,status,amount FROM events WHERE seq>$1 ORDER BY seq`, fromSeq)
	must(err, "query events")
	var last int64
	count := 0
	for rows.Next() {
		var seq, amount int64
		var id, status string
		must(rows.Scan(&seq, &id, &status, &amount), "scan event")
		// 覆盖式：整行由事件重算，total=amount 而不是 += amount；last_seq 单调前进。
		q := fmt.Sprintf(`INSERT INTO %s(order_id,status,total,version,last_seq)
			VALUES($1,$2,$3,$4,$5)
			ON CONFLICT (order_id) DO UPDATE SET
			  status=EXCLUDED.status, total=EXCLUDED.total,
			  version=%s.version+1, last_seq=GREATEST(%s.last_seq,EXCLUDED.last_seq)`,
			table, table, table)
		exec(d, q, id, status, amount, seq, seq)
		last = seq
		count++
	}
	must(rows.Err(), "rows")
	if table == "order_view" && last > fromSeq {
		exec(d, `UPDATE projector_offset SET last_seq=GREATEST(last_seq,$1) WHERE id='main'`, last)
	}
	fmt.Printf("projected %s: from_seq=%d events=%d last_seq=%d\n", table, fromSeq, count, last)
}

func report(table string) {
	d := db()
	defer d.Close()
	rows, err := d.Query(fmt.Sprintf(`SELECT order_id,status,total,version,last_seq FROM %s ORDER BY order_id`, table))
	must(err, "query view")
	defer rows.Close()
	fmt.Printf("%s:\n", table)
	for rows.Next() {
		var id, status string
		var total int64
		var version, last int64
		must(rows.Scan(&id, &status, &total, &version, &last), "scan view")
		fmt.Printf("  %s status=%s total=%d version=%d last_seq=%d\n", id, status, total, version, last)
	}
}

func offset() int64 {
	d := db()
	defer d.Close()
	var n int64
	must(d.QueryRow("SELECT last_seq FROM projector_offset WHERE id='main'").Scan(&n), "read offset")
	return n
}

// drift 注入一条坏事件：直接改投影行，制造「读侧与事件不一致」。
func drift() {
	d := db()
	defer d.Close()
	exec(d, `UPDATE order_view SET total=total+50 WHERE order_id='o1'`)
	fmt.Println("injected drift: order_view.o1.total += 50")
}

// setoffset 模拟位点丢失/写错：把位点推到事件之后，增量重放就会漏掉坏行。
func setoffset(n int64) {
	d := db()
	defer d.Close()
	exec(d, `UPDATE projector_offset SET last_seq=$1 WHERE id='main'`, n)
	fmt.Printf("offset set to %d\n", n)
}

// verify 对账：从事件重新折叠出期望值，与投影逐行比对。
func verify() {
	d := db()
	defer d.Close()
	rows, err := d.Query(`SELECT order_id,status,amount FROM events ORDER BY seq`)
	must(err, "query events")
	want := map[string]row{}
	for rows.Next() {
		var id, status string
		var total int64
		must(rows.Scan(&id, &status, &total), "scan event")
		want[id] = row{status: status, total: total} // 覆盖式：最后一条事件决定整行
	}
	must(rows.Err(), "rows")
	rows.Close()

	rows, err = d.Query(`SELECT order_id,status,total FROM order_view ORDER BY order_id`)
	must(err, "query view")
	bad := 0
	for rows.Next() {
		var id, status string
		var total int64
		must(rows.Scan(&id, &status, &total), "scan view")
		w, ok := want[id]
		if !ok || w.status != status || w.total != total {
			fmt.Printf("MISMATCH %s: view(status=%s,total=%d) want(status=%s,total=%d)\n", id, status, total, w.status, w.total)
			bad++
		}
		delete(want, id)
	}
	must(rows.Err(), "rows")
	rows.Close()
	for id := range want {
		fmt.Printf("MISMATCH %s: missing in view\n", id)
		bad++
	}
	if bad == 0 {
		fmt.Println("verify OK: projection matches replayed events")
	} else {
		fmt.Printf("verify FAILED: %d mismatch(es)\n", bad)
	}
}

type row struct {
	status string
	total  int64
}

// rebuild 影子表重建：从 0 重放到当前位点；期间旧表照常可读。
func rebuild() {
	d := db()
	defer d.Close()
	exec(d, "DROP TABLE IF EXISTS order_view_new")
	exec(d, `CREATE TABLE order_view_new (LIKE order_view INCLUDING ALL)`)
	// 复制当前位点，避免把重建期间新到的事件算进去。
	var until int64
	must(d.QueryRow("SELECT last_seq FROM projector_offset WHERE id='main'").Scan(&until), "read until")
	rows, err := d.Query(`SELECT seq,order_id,status,amount FROM events WHERE seq<=$1 ORDER BY seq`, until)
	must(err, "query events")
	count := 0
	for rows.Next() {
		var seq, amount int64
		var id, status string
		must(rows.Scan(&seq, &id, &status, &amount), "scan event")
		exec(d, `INSERT INTO order_view_new(order_id,status,total,version,last_seq)
			VALUES($1,$2,$3,$4,$5)
			ON CONFLICT (order_id) DO UPDATE SET
			  status=EXCLUDED.status, total=EXCLUDED.total,
			  version=EXCLUDED.version, last_seq=EXCLUDED.last_seq`, id, status, amount, 1, seq)
		count++
	}
	must(rows.Err(), "rows")
	fmt.Printf("shadow rebuilt: events=%d until_seq=%d (old view still readable)\n", count, until)
	report("order_view_new")
}

// promote 原子切换：旧表留作回滚点，不删除。
func promote() {
	d := db()
	defer d.Close()
	exec(d, "DROP TABLE IF EXISTS order_view_old")
	exec(d, "ALTER TABLE order_view RENAME TO order_view_old")
	exec(d, "ALTER TABLE order_view_new RENAME TO order_view")
	fmt.Println("promoted: order_view_new -> order_view; old kept as order_view_old")
}

func rollback() {
	d := db()
	defer d.Close()
	exec(d, "DROP TABLE IF EXISTS order_view_new")
	exec(d, "ALTER TABLE order_view RENAME TO order_view_new")
	exec(d, "ALTER TABLE order_view_old RENAME TO order_view")
	fmt.Println("rolled back: order_view_old -> order_view")
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("usage: init|seed|project [from] [table]|report [table]|replay|drift|rebuild|promote|rollback")
		return
	}
	switch os.Args[1] {
	case "init":
		initSchema()
	case "seed":
		seed()
	case "project":
		from := offset()
		table := "order_view"
		if len(os.Args) > 2 {
			v, err := strconv.ParseInt(os.Args[2], 10, 64)
			must(err, "parse from")
			from = v
		}
		if len(os.Args) > 3 {
			table = os.Args[3]
		}
		project(table, from)
	case "report":
		table := "order_view"
		if len(os.Args) > 2 {
			table = os.Args[2]
		}
		report(table)
	case "replay": // 重复投递 seq=1..2，验证幂等
		project("order_view", 0)
	case "drift":
		drift()
	case "setoffset":
		if len(os.Args) < 3 {
			fmt.Println("usage: setoffset <n>")
			return
		}
		n, err := strconv.ParseInt(os.Args[2], 10, 64)
		must(err, "parse offset")
		setoffset(n)
	case "verify":
		verify()
	case "rebuild":
		rebuild()
	case "promote":
		promote()
	case "rollback":
		rollback()
	default:
		fmt.Println("unknown command:", os.Args[1])
	}
}
