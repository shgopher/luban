package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

const (
	paymentAddr = "127.0.0.1:18112"
	demoUser    = "u2412"
	demoSku     = "s2412"
)

var orderIDs = []string{"ok2412", "nostock2412", "limit2412", "payfail2412", "lostack2412", "unknown2412"}

type execer interface {
	Exec(query string, args ...any) (sql.Result, error)
}

func fail(format string, args ...any) {
	fmt.Printf("ERR "+format+"\n", args...)
	os.Exit(2)
}

func compactErr(err error) string {
	s := err.Error()
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return s
}

func openDB(dsn string) *sql.DB {
	db, err := sql.Open("mysql", dsn)
	if err == nil {
		err = db.Ping()
	}
	if err != nil {
		fail("连接失败：%v", compactErr(err))
	}
	return db
}

func execSQL(e execer, stmt string, args ...any) {
	if _, err := e.Exec(stmt, args...); err != nil {
		fail("SQL 失败：%v", compactErr(err))
	}
}

func affected(res sql.Result, err error) int64 {
	if err != nil {
		fail("UPDATE 失败：%v", compactErr(err))
	}
	n, _ := res.RowsAffected()
	return n
}

func setup(db *sql.DB) {
	execSQL(db, `CREATE TABLE IF NOT EXISTS fs2412_orders (
		order_id VARCHAR(64) PRIMARY KEY, user_id VARCHAR(32) NOT NULL,
		sku VARCHAR(32) NOT NULL, state VARCHAR(24) NOT NULL) ENGINE=InnoDB`)
	execSQL(db, `CREATE TABLE IF NOT EXISTS fs2412_buycnt (
		user_id VARCHAR(32) PRIMARY KEY, used INT NOT NULL) ENGINE=InnoDB`)
	execSQL(db, `CREATE TABLE IF NOT EXISTS fs2412_stock (
		sku VARCHAR(32) PRIMARY KEY, remaining INT NOT NULL) ENGINE=InnoDB`)
	execSQL(db, `CREATE TABLE IF NOT EXISTS fs2412_sold (
		sku VARCHAR(32) PRIMARY KEY, sold INT NOT NULL) ENGINE=InnoDB`)
	execSQL(db, `CREATE TABLE IF NOT EXISTS fs2412_history (
		order_id VARCHAR(64) PRIMARY KEY, user_id VARCHAR(32) NOT NULL,
		sku VARCHAR(32) NOT NULL, state VARCHAR(16) NOT NULL) ENGINE=InnoDB`)
	execSQL(db, `CREATE TABLE IF NOT EXISTS fs2412_events (
		event_id VARCHAR(80) PRIMARY KEY, order_id VARCHAR(64) NOT NULL,
		kind VARCHAR(32) NOT NULL, status TINYINT NOT NULL DEFAULT 0) ENGINE=InnoDB`)
	execSQL(db, `CREATE TABLE IF NOT EXISTS fs2412_actions (
		order_id VARCHAR(64) NOT NULL, step VARCHAR(64) NOT NULL,
		applied TINYINT NOT NULL DEFAULT 0, PRIMARY KEY(order_id, step)) ENGINE=InnoDB`)
}

// reset 用 UPSERT 把计数钉回初值；不删任何行或表，重跑可复现。
func reset(db *sql.DB, used, remaining, sold int) {
	execSQL(db, `INSERT INTO fs2412_buycnt VALUES(?,?) ON DUPLICATE KEY UPDATE used=VALUES(used)`, demoUser, used)
	execSQL(db, `INSERT INTO fs2412_stock VALUES(?,?) ON DUPLICATE KEY UPDATE remaining=VALUES(remaining)`, demoSku, remaining)
	execSQL(db, `INSERT INTO fs2412_sold VALUES(?,?) ON DUPLICATE KEY UPDATE sold=VALUES(sold)`, demoSku, sold)
	for _, id := range orderIDs {
		execSQL(db, `INSERT INTO fs2412_orders VALUES(?,?,?,'INIT')
			ON DUPLICATE KEY UPDATE state='INIT', user_id=VALUES(user_id), sku=VALUES(sku)`, id, demoUser, demoSku)
		execSQL(db, `INSERT INTO fs2412_history VALUES(?,?,?,'PENDING')
			ON DUPLICATE KEY UPDATE state='PENDING', user_id=VALUES(user_id), sku=VALUES(sku)`, id, demoUser, demoSku)
		for _, eid := range []string{id + ":created", id + ":paid"} {
			kind := "order.created"
			if strings.HasSuffix(eid, ":paid") {
				kind = "pay.succeeded"
			}
			execSQL(db, `INSERT INTO fs2412_events(event_id,order_id,kind,status) VALUES(?,?,?,0)
				ON DUPLICATE KEY UPDATE status=0, order_id=VALUES(order_id), kind=VALUES(kind)`, eid, id, kind)
		}
		for _, step := range []string{"times", "stock", "undo_times", "undo_stock", "sold:" + id, "hist:" + id} {
			execSQL(db, `INSERT INTO fs2412_actions(order_id,step,applied) VALUES(?,?,0)
				ON DUPLICATE KEY UPDATE applied=0`, id, step)
		}
	}
}

// createOrder 把订单行和订单事件放进同一个本地事务：落库成功就有事件可追。
// 同一个 orderID 重试走 UPSERT，避免把自己撞成新单；真正的重复建单留给 duplicateOrder 演示。
func createOrder(db *sql.DB, id string) string {
	tx, err := db.Begin()
	if err != nil {
		return compactErr(err)
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`INSERT INTO fs2412_orders(order_id,user_id,sku,state) VALUES(?,?,?,'INIT')
		ON DUPLICATE KEY UPDATE state='INIT', user_id=VALUES(user_id), sku=VALUES(sku)`, id, demoUser, demoSku); err != nil {
		return compactErr(err)
	}
	if _, err = tx.Exec(`INSERT INTO fs2412_events(event_id,order_id,kind,status) VALUES(?,?,'order.created',0)
		ON DUPLICATE KEY UPDATE status=0`, id+":created", id); err != nil {
		return compactErr(err)
	}
	if err = tx.Commit(); err != nil {
		return compactErr(err)
	}
	return ""
}

// duplicateOrder 故意不走 UPSERT：重复提交同一个 orderID 时让数据库唯一键说话。
func duplicateOrder(db *sql.DB, id string) string {
	_, err := db.Exec(`INSERT INTO fs2412_orders(order_id,user_id,sku,state) VALUES(?,?,?,'INIT')`, id, demoUser, demoSku)
	if err != nil {
		return compactErr(err)
	}
	return "unexpected success"
}

// once 是数据库里的幂等栅栏：同一 (order_id, step) 只有第一次返回 true。
func once(e execer, id, step string) bool {
	execSQL(e, `INSERT INTO fs2412_actions(order_id,step,applied) VALUES(?,?,0)
		ON DUPLICATE KEY UPDATE applied=applied`, id, step)
	return affected(e.Exec(`UPDATE fs2412_actions SET applied=1
		WHERE order_id=? AND step=? AND applied=0`, id, step)) == 1
}

func setState(db *sql.DB, id, from, to string) {
	affected(db.Exec(`UPDATE fs2412_orders SET state=? WHERE order_id=? AND state=?`, to, id, from))
}

func compensate(db *sql.DB, id string) {
	if once(db, id, "undo_stock") {
		affected(db.Exec(`UPDATE fs2412_stock SET remaining=remaining+1
			WHERE sku=? AND EXISTS(SELECT 1 FROM fs2412_orders WHERE order_id=? AND state='STOCK_DEDUCTED')`, demoSku, id))
	}
	if once(db, id, "undo_times") {
		affected(db.Exec(`UPDATE fs2412_buycnt SET used=used-2 WHERE user_id=? AND used>=2`, demoUser))
	}
}

func markPaid(db *sql.DB, id string) {
	tx, err := db.Begin()
	if err != nil {
		fail("开启事务失败：%v", compactErr(err))
	}
	defer tx.Rollback()
	execSQL(tx, `UPDATE fs2412_orders SET state='PAID' WHERE order_id=? AND state IN ('STOCK_DEDUCTED','PAYING','PENDING_RECONCILE')`, id)
	execSQL(tx, `INSERT INTO fs2412_events(event_id,order_id,kind,status) VALUES(?,?,'pay.succeeded',0)
		ON DUPLICATE KEY UPDATE status=0`, id+":paid", id)
	if err = tx.Commit(); err != nil {
		fail("提交失败：%v", compactErr(err))
	}
}

// postPay 是「已售 +1、写购买历史」的幂等实现；重复事件不会加第二遍。
func postPay(db *sql.DB, id string) string {
	tx, err := db.Begin()
	if err != nil {
		fail("开启事务失败：%v", compactErr(err))
	}
	defer tx.Rollback()
	var sr, hr int64
	if once(tx, id, "sold:"+id) {
		sr = affected(tx.Exec(`UPDATE fs2412_sold SET sold=sold+1 WHERE sku=?`, demoSku))
	}
	if once(tx, id, "hist:"+id) {
		hr = affected(tx.Exec(`UPDATE fs2412_history SET state='WRITTEN'
			WHERE order_id=? AND state<>'WRITTEN'`, id))
	}
	execSQL(tx, `UPDATE fs2412_orders SET state='DONE' WHERE order_id=? AND state='PAID'`, id)
	if err = tx.Commit(); err != nil {
		fail("提交失败：%v", compactErr(err))
	}
	return fmt.Sprintf("sold_rows=%d hist_rows=%d", sr, hr)
}

func snapshot(db *sql.DB, id, note string) {
	var state string
	var used, remaining, sold, written, actions int
	err := db.QueryRow(`SELECT o.state,b.used,s.remaining,so.sold
		FROM fs2412_orders o JOIN fs2412_buycnt b ON b.user_id=o.user_id
		JOIN fs2412_stock s ON s.sku=o.sku JOIN fs2412_sold so ON so.sku=o.sku
		WHERE o.order_id=?`, id).Scan(&state, &used, &remaining, &sold)
	if err != nil {
		fail("查快照失败：%v", compactErr(err))
	}
	if err = db.QueryRow(`SELECT COUNT(*) FROM fs2412_history WHERE order_id=? AND state='WRITTEN'`, id).Scan(&written); err != nil {
		fail("查历史失败：%v", compactErr(err))
	}
	if err = db.QueryRow(`SELECT COUNT(*) FROM fs2412_actions WHERE order_id=? AND applied=1`, id).Scan(&actions); err != nil {
		fail("查栅栏失败：%v", compactErr(err))
	}
	fmt.Printf("%-12s %-18s used=%d remaining=%d sold=%d written=%d actions=%d %s\n",
		id, state, used, remaining, sold, written, actions, note)
}

var (
	queryMu sync.Mutex
	queryN  = map[string]int{}
)

func writeResult(w http.ResponseWriter, code int, result string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	fmt.Fprintf(w, `{"result":%q}`, result)
}

// startPayments 是真实的本机 HTTP 支付桩：402、408、回包丢失都靠真请求产生。
func startPayments() {
	mux := http.NewServeMux()
	mux.HandleFunc("/charge", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("order")
		switch {
		case strings.HasPrefix(id, "lostack"):
			time.Sleep(1500 * time.Millisecond)
			writeResult(w, 200, "PAID")
		case strings.HasPrefix(id, "payfail"):
			writeResult(w, 402, "FAILED")
		case strings.HasPrefix(id, "unknown"):
			writeResult(w, 408, "UNKNOWN")
		default:
			writeResult(w, 200, "PAID")
		}
	})
	mux.HandleFunc("/query", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("order")
		if strings.HasPrefix(id, "unknown") {
			queryMu.Lock()
			queryN[id]++
			n := queryN[id]
			queryMu.Unlock()
			if n == 1 {
				writeResult(w, 200, "UNKNOWN")
			} else {
				writeResult(w, 200, "PAID")
			}
			return
		}
		if strings.HasPrefix(id, "payfail") {
			writeResult(w, 200, "FAILED")
			return
		}
		writeResult(w, 200, "PAID")
	})
	ln, err := net.Listen("tcp", paymentAddr)
	if err != nil {
		fail("支付桩监听失败：%v", compactErr(err))
	}
	go http.Serve(ln, mux)
}

func callPay(client *http.Client, path, id string) (string, string) {
	ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", "http://"+paymentAddr+path+"?order="+url.QueryEscape(id), nil)
	if err != nil {
		fail("构造请求失败：%v", compactErr(err))
	}
	resp, err := client.Do(req)
	if err != nil {
		return "TIMEOUT", compactErr(err)
	}
	defer resp.Body.Close()
	var body struct {
		Result string `json:"result"`
	}
	if err = json.NewDecoder(resp.Body).Decode(&body); err != nil {
		fail("解析响应失败：%v", compactErr(err))
	}
	return body.Result, fmt.Sprintf("HTTP %d %s", resp.StatusCode, body.Result)
}

// run 把七步链路压进一次调用：每一步只做一件事，失败就按反方向补偿。
func run(db *sql.DB, client *http.Client, id string) {
	if e := createOrder(db, id); e != "" {
		fmt.Printf("%-12s create_fail=%s\n", id, e)
		return
	}
	note := ""
	if !once(db, id, "times") {
		note = "times already applied"
	}
	if affected(db.Exec(`UPDATE fs2412_buycnt SET used=used+2 WHERE user_id=? AND used+2<=2`, demoUser)) == 0 {
		setState(db, id, "INIT", "CANCELLED")
		snapshot(db, id, "limit rows=0")
		return
	}
	setState(db, id, "INIT", "TIMES_DEDUCTED")
	if affected(db.Exec(`UPDATE fs2412_stock SET remaining=remaining-1 WHERE sku=? AND remaining>=1`, demoSku)) == 0 {
		compensate(db, id)
		setState(db, id, "TIMES_DEDUCTED", "CANCELLED")
		snapshot(db, id, "stock rows=0 -> undo times")
		return
	}
	setState(db, id, "TIMES_DEDUCTED", "STOCK_DEDUCTED")
	pay, detail := callPay(client, "/charge", id)
	note = detail
	switch pay {
	case "PAID":
		markPaid(db, id)
		note += " post=" + postPay(db, id)
	case "FAILED":
		compensate(db, id)
		setState(db, id, "STOCK_DEDUCTED", "ROLLED_BACK")
	case "TIMEOUT", "UNKNOWN":
		setState(db, id, "STOCK_DEDUCTED", "PAYING")
		qpay, qdetail := callPay(client, "/query", id)
		note += " query=" + qdetail
		switch qpay {
		case "PAID":
			markPaid(db, id)
			note += " post=" + postPay(db, id)
		case "FAILED":
			compensate(db, id)
			setState(db, id, "PAYING", "ROLLED_BACK")
		default:
			setState(db, id, "PAYING", "PENDING_RECONCILE")
		}
	}
	snapshot(db, id, note)
}

// reconcile 是最后一道闸：支付终态从 UNKNOWN 变成 PAID 后，把挂起单推到 DONE。
func reconcile(db *sql.DB, client *http.Client, id string) {
	pay, detail := callPay(client, "/query", id)
	if pay != "PAID" {
		snapshot(db, id, "reconcile query="+detail+"（继续挂起）")
		return
	}
	markPaid(db, id)
	snapshot(db, id, "reconcile query="+detail+" post="+postPay(db, id))
}

func main() {
	dsn := os.Getenv("LUBAN2412_DSN")
	if dsn == "" {
		dsn = "outbox:saga123@tcp(127.0.0.1:13346)/outbox246?parseTime=true"
	}
	db := openDB(dsn)
	defer db.Close()
	var version string
	if err := db.QueryRow(`SELECT VERSION()`).Scan(&version); err != nil {
		fail("查版本失败：%v", compactErr(err))
	}
	fmt.Printf("mysql=%s go=%s payment=http://%s\n", version, runtime.Version(), paymentAddr)
	setup(db)
	startPayments()
	client := &http.Client{Timeout: 2 * time.Second}

	fmt.Println("-- A 正常单 + 重放 + 重复建单")
	reset(db, 0, 2, 0)
	run(db, client, "ok2412")
	snapshot(db, "ok2412", "replay post="+postPay(db, "ok2412"))
	if e := duplicateOrder(db, "ok2412"); e != "" {
		fmt.Printf("%-12s duplicate_create=%s\n", "ok2412", e)
	}

	fmt.Println("-- B 库存不足")
	reset(db, 0, 0, 1)
	run(db, client, "nostock2412")

	fmt.Println("-- C 超过限购")
	reset(db, 2, 2, 1)
	run(db, client, "limit2412")

	fmt.Println("-- D 支付明确失败")
	reset(db, 0, 2, 1)
	run(db, client, "payfail2412")

	fmt.Println("-- E 支付回包丢失，查到已付")
	reset(db, 0, 2, 1)
	run(db, client, "lostack2412")

	fmt.Println("-- F 支付终态未知，对账后推进")
	reset(db, 0, 2, 1)
	run(db, client, "unknown2412")
	reconcile(db, client, "unknown2412")
}
