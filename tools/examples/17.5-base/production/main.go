package main

import (
	"database/sql"
	"fmt"
	"os"
	"strings"

	_ "github.com/go-sql-driver/mysql"
)

const defaultDSN = "base175:base175@tcp(127.0.0.1:13375)/base175?parseTime=true"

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

func exec(db *sql.DB, stmt string, args ...any) {
	if _, err := db.Exec(stmt, args...); err != nil {
		fail("SQL 失败：%v", compactErr(err))
	}
}

func setup(db *sql.DB) {
	exec(db, `CREATE TABLE IF NOT EXISTS orders175 (
		id VARCHAR(32) PRIMARY KEY, state VARCHAR(16) NOT NULL, amount INT NOT NULL) ENGINE=InnoDB`)
	exec(db, `CREATE TABLE IF NOT EXISTS gateway175 (
		id VARCHAR(32) PRIMARY KEY, result VARCHAR(16) NOT NULL) ENGINE=InnoDB`)
	exec(db, `CREATE TABLE IF NOT EXISTS events175 (
		event_id VARCHAR(64) PRIMARY KEY, order_id VARCHAR(32) NOT NULL,
		result VARCHAR(16) NOT NULL, applied TINYINT NOT NULL DEFAULT 0) ENGINE=InnoDB`)
	exec(db, `CREATE TABLE IF NOT EXISTS compensations175 (
		order_id VARCHAR(32) PRIMARY KEY, action VARCHAR(32) NOT NULL,
		note VARCHAR(64) NOT NULL) ENGINE=InnoDB`)

	// 每次运行把固定三单钉回初始态；只 upsert，不删任何行或表。
	for _, o := range []struct{ id, state string; amount int }{
		{"o-1", "CREATED", 100}, {"o-2", "PAYING", 200}, {"o-3", "PAYING", 300},
	} {
		exec(db, `INSERT INTO orders175(id,state,amount) VALUES(?,?,?)
			ON DUPLICATE KEY UPDATE state=VALUES(state), amount=VALUES(amount)`, o.id, o.state, o.amount)
	}
	for _, g := range []struct{ id, result string }{
		{"o-1", "SUCCESS"}, {"o-2", "SUCCESS"}, {"o-3", "FAILED"},
	} {
		exec(db, `INSERT INTO gateway175(id,result) VALUES(?,?)
			ON DUPLICATE KEY UPDATE result=VALUES(result)`, g.id, g.result)
	}
}

func stateOf(result string) string {
	if result == "SUCCESS" {
		return "PAID"
	}
	return "CANCELLED"
}

func orderState(db *sql.DB, id string) string {
	var s string
	if err := db.QueryRow(`SELECT state FROM orders175 WHERE id=?`, id).Scan(&s); err != nil {
		fail("查订单失败：%v", compactErr(err))
	}
	return s
}

// applyCallback 把「事件唯一键 + 状态条件更新 + 业务流水」放进一个本地事务。
// upsert=true 用于首次投递：历史行存在时把它钉回未处理，让示例可反复运行而不删数据。
// upsert=false 用于重复投递：普通 INSERT 撞真实 1062。
func applyCallback(db *sql.DB, eventID, orderID, result string, upsert bool) (string, error) {
	tx, err := db.Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()

	if upsert {
		_, err = tx.Exec(`INSERT INTO events175(event_id,order_id,result,applied) VALUES(?,?,?,0)
			ON DUPLICATE KEY UPDATE order_id=VALUES(order_id), result=VALUES(result), applied=0`,
			eventID, orderID, result)
	} else {
		_, err = tx.Exec(`INSERT INTO events175(event_id,order_id,result) VALUES(?,?,?)`,
			eventID, orderID, result)
	}
	if err != nil {
		return "", err
	}
	r, err := tx.Exec(`UPDATE orders175 SET state=? WHERE id=? AND state IN ('CREATED','PAYING')`,
		stateOf(result), orderID)
	if err != nil {
		return "", err
	}
	n, err := r.RowsAffected()
	if err != nil {
		return "", err
	}
	if n > 0 {
		if _, err = tx.Exec(`UPDATE events175 SET applied=1 WHERE event_id=?`, eventID); err != nil {
			return "", err
		}
	}
	if err = tx.Commit(); err != nil {
		return "", err
	}
	return fmt.Sprintf("event=%s order=%s state=%s applied=%v", eventID, orderID, stateOf(result), n > 0), nil
}

// reconcile 向权威源（这里用 gateway175 代替）查询悬挂单，并补上状态与补偿流水。
func reconcile(db *sql.DB) (int, int) {
	rows, err := db.Query(`SELECT o.id, g.result FROM orders175 o
		JOIN gateway175 g ON o.id=g.id WHERE o.state='PAYING' ORDER BY o.id`)
	if err != nil {
		fail("查悬挂单失败：%v", compactErr(err))
	}
	type item struct{ id, result string }
	var pending []item
	for rows.Next() {
		var it item
		if err = rows.Scan(&it.id, &it.result); err != nil {
			fail("读悬挂单失败：%v", compactErr(err))
		}
		pending = append(pending, it)
	}
	rows.Close()

	recovered, compensated := 0, 0
	for _, it := range pending {
		tx, err := db.Begin()
		if err != nil {
			fail("开事务失败：%v", compactErr(err))
		}
		r, err := tx.Exec(`UPDATE orders175 SET state=? WHERE id=? AND state='PAYING'`,
			stateOf(it.result), it.id)
		if err != nil {
			tx.Rollback()
			fail("补状态失败：%v", compactErr(err))
		}
		n, _ := r.RowsAffected()
		if n > 0 {
			if it.result == "SUCCESS" {
				recovered++
			} else {
				compensated++
				// 补偿是一条新业务动作，不是把之前的写入「撤销掉」。
				if _, err = tx.Exec(`INSERT INTO compensations175(order_id,action,note) VALUES(?,?,?)
					ON DUPLICATE KEY UPDATE action=VALUES(action), note=VALUES(note)`,
					it.id, "CANCEL_RESERVATION", "gateway failed; release stock"); err != nil {
					tx.Rollback()
					fail("写补偿流水失败：%v", compactErr(err))
				}
			}
		}
		if err = tx.Commit(); err != nil {
			fail("提交补偿失败：%v", compactErr(err))
		}
	}
	return recovered, compensated
}

func pendingCount(db *sql.DB) int {
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM orders175 o
		JOIN gateway175 g ON o.id=g.id WHERE o.state='PAYING'`).Scan(&n); err != nil {
		fail("查待对账失败：%v", compactErr(err))
	}
	return n
}

func printStates(db *sql.DB, label string) {
	rows, err := db.Query(`SELECT id,state FROM orders175 ORDER BY id`)
	if err != nil {
		fail("查订单失败：%v", compactErr(err))
	}
	parts := []string{}
	for rows.Next() {
		var id, state string
		if err = rows.Scan(&id, &state); err != nil {
			fail("读订单失败：%v", compactErr(err))
		}
		parts = append(parts, id+"="+state)
	}
	rows.Close()
	fmt.Printf("%s：%s\n", label, strings.Join(parts, " "))
}

func main() {
	dsn := os.Getenv("LUBAN175_DSN")
	if dsn == "" {
		dsn = defaultDSN
	}
	if len(os.Args) > 1 && os.Args[1] == "--dry-run" {
		fmt.Println("dry-run：只打印计划，不连库、不写任何行")
		fmt.Println("计划：建 4 张表 IF NOT EXISTS；upsert 3 条订单与 3 条权威结果；演示回调幂等、悬挂补单、失败补偿")
		return
	}

	db := openDB(dsn)
	defer db.Close()
	setup(db)

	fmt.Println("== 固定初始状态（每次运行 upsert 回初值，不删表不删行） ==")
	printStates(db, "orders175")
	fmt.Println("gateway175：o-1=SUCCESS o-2=SUCCESS o-3=FAILED")

	fmt.Println("\n== 回调幂等：同一个 event_id 投两次 ==")
	msg, err := applyCallback(db, "evt-1", "o-1", "SUCCESS", true)
	if err != nil {
		fail("首次回调失败：%v", compactErr(err))
	}
	fmt.Println("第1次：" + msg)
	_, err = applyCallback(db, "evt-1", "o-1", "SUCCESS", false)
	if err != nil {
		fmt.Println("第2次：" + compactErr(err))
	} else {
		fmt.Println("第2次：意外成功（幂等失效）")
	}
	fmt.Println("重复回调后 o-1=" + orderState(db, "o-1"))

	fmt.Println("\n== 对账前：o-2 / o-3 的回调丢了，停在 PAYING ==")
	fmt.Printf("待对账悬挂单=%d 条\n", pendingCount(db))
	printStates(db, "对账前")

	fmt.Println("\n== 对账：查权威源，补状态，失败单追加补偿流水 ==")
	recovered, compensated := reconcile(db)
	fmt.Printf("查询补回 %d 单，确认失败并补偿 %d 单\n", recovered, compensated)
	recovered2, compensated2 := reconcile(db)
	fmt.Printf("重复对账：补回 %d 单，补偿 %d 单，待对账=%d 条\n",
		recovered2, compensated2, pendingCount(db))

	var comp string
	if err = db.QueryRow(`SELECT action FROM compensations175 WHERE order_id='o-3'`).Scan(&comp); err != nil {
		fail("查补偿流水失败：%v", compactErr(err))
	}
	fmt.Println("补偿流水：o-3=" + comp + "（新写入的一行业务动作，不是回滚）")

	fmt.Println("\n== 最终状态 ==")
	printStates(db, "orders175")
	var mismatch int
	if err = db.QueryRow(`SELECT COUNT(*) FROM orders175 o
		JOIN gateway175 g ON o.id=g.id
		WHERE o.state <> CASE WHEN g.result='SUCCESS' THEN 'PAID' ELSE 'CANCELLED' END`).Scan(&mismatch); err != nil {
		fail("查不一致失败：%v", compactErr(err))
	}
	fmt.Printf("与权威源不一致 %d 单\n", mismatch)
}
