// 32.1 生产版：真连 MySQL 8.0.46，写侧 orders + outbox 同事务，读侧 order_view + 位点。
// 子命令：init | place <id> <amount> | pay <id> | project | query <id> [--consistent] | replay <fromSeq>
// 账号与端口见 README.md；程序只写自己的演示库表，不删容器、不动远程对象。
package main

import (
	"database/sql"
	"fmt"
	"os"
	"strconv"

	_ "github.com/go-sql-driver/mysql"
)

func dsn(dbName string) string {
	pw := os.Getenv("LUBAN321_MYSQL_PASSWORD")
	if pw == "" {
		pw = "root"
	}
	port := os.Getenv("LUBAN321_MYSQL_PORT")
	if port == "" {
		port = "13306"
	}
	return "root:" + pw + "@tcp(127.0.0.1:" + port + ")/" + dbName + "?parseTime=true"
}

func openDB(name string) *sql.DB {
	db, err := sql.Open("mysql", dsn(name))
	must(err, "open "+name)
	must(db.Ping(), "ping "+name)
	return db
}

func must(err error, what string) {
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", what, err)
		os.Exit(1)
	}
}

func exec(db *sql.DB, q string, args ...any) sql.Result {
	res, err := db.Exec(q, args...)
	must(err, q)
	return res
}

func initSchema() {
	admin := openDB("")
	defer admin.Close()
	exec(admin, "CREATE DATABASE IF NOT EXISTS cqrs_write")
	exec(admin, "CREATE DATABASE IF NOT EXISTS cqrs_read")

	w := openDB("cqrs_write")
	defer w.Close()
	exec(w, `CREATE TABLE IF NOT EXISTS orders (
		id VARCHAR(32) PRIMARY KEY, amount INT NOT NULL, status VARCHAR(16) NOT NULL,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP)`)
	exec(w, `CREATE TABLE IF NOT EXISTS outbox (
		seq BIGINT AUTO_INCREMENT PRIMARY KEY, agg_id VARCHAR(32) NOT NULL,
		event_type VARCHAR(32) NOT NULL, payload JSON NOT NULL,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP)`)

	r := openDB("cqrs_read")
	defer r.Close()
	exec(r, `CREATE TABLE IF NOT EXISTS order_view (
		id VARCHAR(32) PRIMARY KEY, amount INT NOT NULL, status VARCHAR(16) NOT NULL,
		updated_seq BIGINT NOT NULL)`)
	exec(r, `CREATE TABLE IF NOT EXISTS projector_offset (
		id INT PRIMARY KEY, last_seq BIGINT NOT NULL)`)
	exec(r, "INSERT IGNORE INTO projector_offset (id, last_seq) VALUES (1, 0)")
	fmt.Println("schema ready: cqrs_write.{orders,outbox} + cqrs_read.{order_view,projector_offset}")
}

// writeOrder 与 appendEvent 必须在同一事务里：业务数据和「要告诉读侧的事」一起落盘。
func writeOrder(w *sql.DB, id string, amount int, status string) {
	tx, err := w.Begin()
	must(err, "begin")
	defer tx.Rollback()
	if status == "placed" {
		_, err = tx.Exec("INSERT INTO orders (id, amount, status) VALUES (?, ?, 'placed')", id, amount)
	} else {
		_, err = tx.Exec("UPDATE orders SET status='paid' WHERE id=?", id)
	}
	must(err, "write orders")
	res, err := tx.Exec(`INSERT INTO outbox (agg_id, event_type, payload)
		VALUES (?, ?, JSON_OBJECT('status', ?, 'amount', ?))`,
		id, "Order"+map[string]string{"placed": "Placed", "paid": "Paid"}[status], status, amount)
	must(err, "append outbox")
	seq, err := res.LastInsertId()
	must(err, "last insert id")
	must(tx.Commit(), "commit")
	fmt.Printf("write id=%s status=%s outbox_seq=%d\n", id, status, seq)
}

// applyEvent 是覆盖式 upsert：同一事件重放一次，行内容不变，所以投影幂等。
func applyEvent(r *sql.DB, seq int64, id, status string, amount int) {
	exec(r, `INSERT INTO order_view (id, amount, status, updated_seq) VALUES (?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE amount=VALUES(amount), status=VALUES(status), updated_seq=VALUES(updated_seq)`,
		id, amount, status, seq)
}

func eventRows(w *sql.DB, minSeq int64, inclusive bool) *sql.Rows {
	op, arg := ">", minSeq
	if inclusive {
		op, arg = ">=", minSeq
	}
	rows, err := w.Query(`SELECT seq, agg_id,
		JSON_UNQUOTE(JSON_EXTRACT(payload, '$.status')),
		JSON_EXTRACT(payload, '$.amount') FROM outbox WHERE seq `+op+` ? ORDER BY seq`, arg)
	must(err, "select outbox")
	return rows
}

func project() {
	w, r := openDB("cqrs_write"), openDB("cqrs_read")
	defer w.Close()
	defer r.Close()
	var last int64
	must(r.QueryRow("SELECT last_seq FROM projector_offset WHERE id=1").Scan(&last), "read offset")
	rows := eventRows(w, last, false)
	n := int64(0)
	for rows.Next() {
		var seq, amount int64
		var id, status string
		must(rows.Scan(&seq, &id, &status, &amount), "scan event")
		applyEvent(r, seq, id, status, int(amount))
		last, n = seq, n+1
	}
	must(rows.Err(), "rows")
	rows.Close()
	// 位点只在整批投影成功后推进，且不允许倒退。
	exec(r, "UPDATE projector_offset SET last_seq=? WHERE id=1 AND last_seq < ?", last, last)
	fmt.Printf("projected events=%d offset=%d\n", n, last)
}

// replay 模拟事件重复投递：重算同一段事件，但不推进位点。
func replay(from int64) {
	w, r := openDB("cqrs_write"), openDB("cqrs_read")
	defer w.Close()
	defer r.Close()
	rows := eventRows(w, from, true)
	n := int64(0)
	for rows.Next() {
		var seq, amount int64
		var id, status string
		must(rows.Scan(&seq, &id, &status, &amount), "scan event")
		applyEvent(r, seq, id, status, int(amount))
		n++
	}
	must(rows.Err(), "rows")
	rows.Close()
	fmt.Printf("replayed from=%d events=%d（位点未动；覆盖式 upsert 不产生重复行）\n", from, n)
}

func query(id string, consistent bool) {
	w, r := openDB("cqrs_write"), openDB("cqrs_read")
	defer w.Close()
	defer r.Close()
	var status string
	var viewSeq int64
	err := r.QueryRow("SELECT status, updated_seq FROM order_view WHERE id=?", id).Scan(&status, &viewSeq)
	if err == sql.ErrNoRows {
		status, viewSeq = "NOT_PROJECTED", 0
	} else {
		must(err, "query view")
	}
	var maxSeq int64
	must(w.QueryRow("SELECT COALESCE(MAX(seq),0) FROM outbox").Scan(&maxSeq), "max seq")
	fmt.Printf("read_model id=%s status=%s view_seq=%d lag=%d\n", id, status, viewSeq, maxSeq-viewSeq)
	if consistent {
		var wStatus string
		must(w.QueryRow("SELECT status FROM orders WHERE id=?", id).Scan(&wStatus), "query write")
		fmt.Printf("write_model id=%s status=%s <- 回退直读写表\n", id, wStatus)
	}
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("usage: init | place <id> <amount> | pay <id> | project | query <id> [--consistent] | replay <fromSeq>")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "init":
		initSchema()
	case "place":
		amount, err := strconv.Atoi(os.Args[3])
		must(err, "amount")
		writeOrder(openDB("cqrs_write"), os.Args[2], amount, "placed")
	case "pay":
		id := os.Args[2]
		w := openDB("cqrs_write")
		defer w.Close()
		var amount int
		must(w.QueryRow("SELECT amount FROM orders WHERE id=?", id).Scan(&amount), "read amount")
		writeOrder(w, id, amount, "paid")
	case "project":
		project()
	case "replay":
		from, err := strconv.ParseInt(os.Args[2], 10, 64)
		must(err, "fromSeq")
		replay(from)
	case "query":
		consistent := len(os.Args) > 3 && os.Args[3] == "--consistent"
		query(os.Args[2], consistent)
	default:
		fmt.Println("unknown command:", os.Args[1])
		os.Exit(2)
	}
}
