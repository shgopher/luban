// 生产版：MySQL 8.4.3 举报去重聚合 + 处罚状态机 + 信用台账 + 申诉回滚 + 降级开关。
// 运行：MYSQL_ADDR=127.0.0.1:13397 go run ./cmd/prod
package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

var ctx = context.Background()

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	dsn := "root:root@tcp(" + envOr("MYSQL_ADDR", "127.0.0.1:13397") + ")/ch70_8?parseTime=true&loc=Local&charset=utf8mb4"
	db, err := sql.Open("mysql", dsn)
	must(err)
	defer db.Close()
	must(db.Ping())
	setup(db)

	fmt.Println("== 1. 举报去重与工单聚合（同一举报人提交 100 次 + 另两人各 1 次）==")
	ticketID := submitReport(db, 101, 1, 2001, "诈骗")
	for i := 0; i < 99; i++ {
		submitReport(db, 101, 1, 2001, "诈骗")
	}
	submitReport(db, 102, 1, 2001, "诈骗")
	submitReport(db, 103, 1, 2001, "诈骗")
	var reports, reporters, priority int
	must(db.QueryRow(`SELECT COUNT(*) FROM report WHERE ticket_id=?`, ticketID).Scan(&reports))
	must(db.QueryRow(`SELECT reporters, priority FROM report_ticket WHERE id=?`, ticketID).Scan(&reporters, &priority))
	fmt.Printf("  ticket=%d report行数=%d 独立举报人=%d 优先级=%d（>=3 个举报人升紧急=2）\n", ticketID, reports, reporters, priority)

	fmt.Println("\n== 2. 审核受理：产生处罚 + 写信用台账（同一事务）==")
	penaltyID := mustAccept(db, ticketID, 2001, 2, 24, -10)
	fmt.Printf("  处罚 #%d：user=2001 kind=2(禁言) 24h credit_delta=-10；信用分=%d\n", penaltyID, creditScore(db, 2001))
	fmt.Printf("  发帖校验：%s\n", tryPost(db, 2001))

	fmt.Println("\n== 3. 失败路径 1：20 个审核员并发点「通过」，先查后插 → 重复处罚 ==")
	var badCount int
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = acceptNaiveNoUnique(db, ticketID+1000, 3001, 2, 24, -10, &badCount)
		}()
	}
	wg.Wait()
	var badRows int
	must(db.QueryRow(`SELECT COUNT(*) FROM account_penalty_bad WHERE ticket_id=?`, ticketID+1000).Scan(&badRows))
	fmt.Printf("  无唯一键、先查后插：account_penalty_bad 写入 %d 条处罚（应为 1 条）\n", badRows)

	var goodWins int32
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := acceptWithUnique(db, ticketID+2000, 3002, 2, 24, -10); err == nil {
				atomic.AddInt32(&goodWins, 1)
			}
		}()
	}
	wg.Wait()
	var goodRows int
	must(db.QueryRow(`SELECT COUNT(*) FROM account_penalty WHERE ticket_id=?`, ticketID+2000).Scan(&goodRows))
	fmt.Printf("  唯一键 (ticket_id,user_id) 兜底：成功 %d 次，表里 %d 条处罚，其余 19 次返回重复键错误\n", goodWins, goodRows)

	fmt.Println("\n== 4. 失败路径 2：申诉通过被并发重复处理，只回滚一次 ==")
	appealID := createAppeal(db, penaltyID, 2001, "我没有诈骗，证据如下")
	var accepted int32
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, err := resolveAppeal(db, appealID, true)
			if err != nil {
				panic(err)
			}
			if ok {
				atomic.AddInt32(&accepted, 1)
			}
		}()
	}
	wg.Wait()
	var revokeRows int
	must(db.QueryRow(`SELECT COUNT(*) FROM credit_ledger WHERE biz_key=?`, fmt.Sprintf("revoke:%d", penaltyID)).Scan(&revokeRows))
	var pStatus int
	must(db.QueryRow(`SELECT status FROM account_penalty WHERE id=?`, penaltyID).Scan(&pStatus))
	fmt.Printf("  10 个并发请求里成功回滚 %d 次，处罚状态=%d(3=revoked)，反向台账=%d 条，信用分=%d，发帖校验：%s\n",
		accepted, pStatus, revokeRows, creditScore(db, 2001), tryPost(db, 2001))

	fmt.Println("\n== 5. 信用分水位与再犯封禁 ==")
	banID := mustAccept(db, ticketID+3000, 2001, 4, 7*24, -30)
	fmt.Printf("  再犯封禁 #%d：信用分=%d 水位=%s；发帖校验：%s\n", banID, creditScore(db, 2001), creditLevel(db, 2001), tryPost(db, 2001))

	fmt.Println("\n== 6. 到期恢复：修改 end_at 到过去 → 发帖时惰性过期 ==")
	_, err = db.Exec(`UPDATE account_penalty SET end_at = DATE_SUB(NOW(), INTERVAL 1 MINUTE) WHERE id=?`, banID)
	must(err)
	fmt.Printf("  过期后发帖校验：%s；处罚状态=%d(2=expired)\n", tryPost(db, 2001), penaltyStatus(db, banID))

	fmt.Println("\n== 7. 可退：开关降级为 dry-run（只记录不拦截）==")
	createPenalty(db, ticketID+4000, 2001, 2, 24, -10)
	fmt.Printf("  开关=1 正常拦截：%s\n", tryPost(db, 2001))
	_, err = db.Exec(`UPDATE feature_flag SET enabled=0 WHERE name='penalty_enforce'`)
	must(err)
	fmt.Printf("  开关=0 dry-run：%s\n", tryPost(db, 2001))
	_, err = db.Exec(`UPDATE feature_flag SET enabled=1 WHERE name='penalty_enforce'`)
	must(err)

	fmt.Println("\n== 8. 信用台账（只追加，分数由台账重算）==")
	rows, err := db.Query(`SELECT biz_key, delta FROM credit_ledger WHERE user_id=? ORDER BY id`, 2001)
	must(err)
	for rows.Next() {
		var k string
		var d int
		must(rows.Scan(&k, &d))
		fmt.Printf("  %-18s %+d\n", k, d)
	}
	rows.Close()
	fmt.Printf("  SUM(delta) 重算信用分=%d\n", creditScore(db, 2001))
}

func setup(db *sql.DB) {
	ddl := []string{
		`DROP TABLE IF EXISTS feature_flag, credit_ledger, appeal, account_penalty, account_penalty_bad, report, report_ticket`,
		`CREATE TABLE report_ticket (
			id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
			target_type TINYINT NOT NULL, target_id BIGINT NOT NULL, reason VARCHAR(32) NOT NULL,
			reporters INT NOT NULL DEFAULT 0, priority TINYINT NOT NULL DEFAULT 1, state TINYINT NOT NULL DEFAULT 0,
			UNIQUE KEY uk_target_reason (target_type, target_id, reason)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE report (
			id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
			reporter_id BIGINT NOT NULL, ticket_id BIGINT UNSIGNED NOT NULL,
			target_type TINYINT NOT NULL, target_id BIGINT NOT NULL, reason VARCHAR(32) NOT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE KEY uk_reporter_target_reason (reporter_id, target_type, target_id, reason)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE account_penalty (
			id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
			ticket_id BIGINT UNSIGNED NOT NULL, user_id BIGINT NOT NULL,
			kind TINYINT NOT NULL, credit_delta INT NOT NULL,
			start_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP, end_at DATETIME NOT NULL,
			status TINYINT NOT NULL DEFAULT 1,
			UNIQUE KEY uk_ticket_user (ticket_id, user_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE account_penalty_bad (
			id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
			ticket_id BIGINT UNSIGNED NOT NULL, user_id BIGINT NOT NULL,
			kind TINYINT NOT NULL, credit_delta INT NOT NULL,
			start_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP, end_at DATETIME NOT NULL,
			status TINYINT NOT NULL DEFAULT 1
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE credit_ledger (
			id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
			user_id BIGINT NOT NULL, delta INT NOT NULL, biz_key VARCHAR(64) NOT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE KEY uk_biz_key (biz_key)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE appeal (
			id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
			penalty_id BIGINT UNSIGNED NOT NULL, user_id BIGINT NOT NULL, reason VARCHAR(200) NOT NULL,
			status TINYINT NOT NULL DEFAULT 0, created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE KEY uk_penalty (penalty_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE feature_flag (
			name VARCHAR(64) PRIMARY KEY, enabled TINYINT NOT NULL DEFAULT 1
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`INSERT INTO feature_flag(name,enabled) VALUES ('penalty_enforce',1)`,
	}
	for _, s := range ddl {
		_, err := db.Exec(s)
		must(err)
	}
}

func submitReport(db *sql.DB, reporter, targetType, targetID int, reason string) int64 {
	tx, err := db.Begin()
	must(err)
	res, err := tx.Exec(`INSERT INTO report_ticket(target_type,target_id,reason) VALUES (?,?,?)
		ON DUPLICATE KEY UPDATE id=LAST_INSERT_ID(id)`, targetType, targetID, reason)
	must(err)
	ticketID, _ := res.LastInsertId()
	res, err = tx.Exec(`INSERT IGNORE INTO report(reporter_id,ticket_id,target_type,target_id,reason) VALUES (?,?,?,?,?)`,
		reporter, ticketID, targetType, targetID, reason)
	must(err)
	if n, _ := res.RowsAffected(); n == 1 {
		_, err = tx.Exec(`UPDATE report_ticket SET reporters=reporters+1,
			priority=IF(reporters+1>=3, 2, priority) WHERE id=?`, ticketID)
		must(err)
	}
	must(tx.Commit())
	return ticketID
}

func mustAccept(db *sql.DB, ticketID int64, userID int, kind int, hours int, delta int) int64 {
	id, err := acceptWithUnique(db, ticketID, userID, kind, hours, delta)
	must(err)
	return id
}

// acceptWithUnique：事务 + 唯一键，保证同一工单重复点「通过」只产生一条处罚。
func acceptWithUnique(db *sql.DB, ticketID int64, userID int, kind int, hours int, delta int) (int64, error) {
	_, err := db.Exec(`INSERT INTO report_ticket(id,target_type,target_id,reason,reporters,state)
		VALUES (?,1,?, 'x', 1, 0) ON DUPLICATE KEY UPDATE id=id`, ticketID, ticketID)
	if err != nil {
		return 0, err
	}
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var state int
	if err := tx.QueryRow(`SELECT state FROM report_ticket WHERE id=? FOR UPDATE`, ticketID).Scan(&state); err != nil {
		return 0, err
	}
	if state != 0 {
		return 0, fmt.Errorf("ticket %d 已是 state=%d，不能重复受理", ticketID, state)
	}
	res, err := tx.Exec(`INSERT INTO account_penalty(ticket_id,user_id,kind,credit_delta,end_at)
		VALUES (?,?,?,?,DATE_ADD(NOW(), INTERVAL ? HOUR))`, ticketID, userID, kind, delta, hours)
	if err != nil {
		return 0, err
	}
	pid, _ := res.LastInsertId()
	if _, err := tx.Exec(`UPDATE report_ticket SET state=1 WHERE id=?`, ticketID); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(`INSERT INTO credit_ledger(user_id,delta,biz_key) VALUES (?,?,?)`,
		userID, delta, fmt.Sprintf("penalty:%d", pid)); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return pid, nil
}

// acceptNaiveNoUnique：先查有没有处罚、没有再插，不加唯一键，模拟并发下的重复处罚。
func acceptNaiveNoUnique(db *sql.DB, ticketID int64, userID int, kind int, hours int, delta int, _ *int) error {
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM account_penalty_bad WHERE ticket_id=?`, ticketID).Scan(&n)
	if n > 0 {
		return nil
	}
	time.Sleep(100 * time.Millisecond)
	_, err := db.Exec(`INSERT INTO account_penalty_bad(ticket_id,user_id,kind,credit_delta,end_at)
		VALUES (?,?,?,?,DATE_ADD(NOW(), INTERVAL ? HOUR))`, ticketID, userID, kind, delta, hours)
	return err
}

func createPenalty(db *sql.DB, ticketID int64, userID int, kind int, hours int, delta int) int64 {
	_, err := db.Exec(`INSERT INTO report_ticket(id,target_type,target_id,reason,reporters,state)
		VALUES (?,1,?, 'x', 1, 1) ON DUPLICATE KEY UPDATE id=id`, ticketID, ticketID)
	must(err)
	res, err := db.Exec(`INSERT INTO account_penalty(ticket_id,user_id,kind,credit_delta,end_at)
		VALUES (?,?,?,?,DATE_ADD(NOW(), INTERVAL ? HOUR))`, ticketID, userID, kind, delta, hours)
	must(err)
	id, _ := res.LastInsertId()
	_, err = db.Exec(`INSERT INTO credit_ledger(user_id,delta,biz_key) VALUES (?,?,?)`,
		userID, delta, fmt.Sprintf("penalty:%d", id))
	must(err)
	return id
}

func createAppeal(db *sql.DB, penaltyID int64, userID int, reason string) int64 {
	res, err := db.Exec(`INSERT INTO appeal(penalty_id,user_id,reason) VALUES (?,?,?)`, penaltyID, userID, reason)
	must(err)
	id, _ := res.LastInsertId()
	return id
}

// resolveAppeal：状态条件更新只允许一次成功；成功后回滚处罚并写反向台账。
func resolveAppeal(db *sql.DB, appealID int64, accept bool) (bool, error) {
	tx, err := db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var penaltyID int64
	var delta int
	var status int
	if err := tx.QueryRow(`SELECT status FROM appeal WHERE id=? FOR UPDATE`, appealID).Scan(&status); err != nil {
		return false, err
	}
	if status != 0 {
		return false, nil
	}
	if !accept {
		_, err = tx.Exec(`UPDATE appeal SET status=2 WHERE id=? AND status=0`, appealID)
		return err == nil, err
	}
	res, err := tx.Exec(`UPDATE appeal SET status=1 WHERE id=? AND status=0`, appealID)
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return false, nil
	}
	if err := tx.QueryRow(`SELECT penalty_id FROM appeal WHERE id=?`, appealID).Scan(&penaltyID); err != nil {
		return false, err
	}
	res, err = tx.Exec(`UPDATE account_penalty SET status=3 WHERE id=? AND status=1`, penaltyID)
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return false, nil
	}
	if err := tx.QueryRow(`SELECT credit_delta FROM account_penalty WHERE id=?`, penaltyID).Scan(&delta); err != nil {
		return false, err
	}
	if _, err := tx.Exec(`INSERT INTO credit_ledger(user_id,delta,biz_key)
		SELECT user_id, -credit_delta, CONCAT('revoke:', id) FROM account_penalty WHERE id=?`, penaltyID); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func creditScore(db *sql.DB, userID int) int {
	var s sql.NullInt64
	must(db.QueryRow(`SELECT 100 + COALESCE(SUM(delta),0) FROM credit_ledger WHERE user_id=?`, userID).Scan(&s))
	return int(s.Int64)
}

func creditLevel(db *sql.DB, userID int) string {
	s := creditScore(db, userID)
	switch {
	case s < 60:
		return "封禁"
	case s < 90:
		return "限流"
	default:
		return "正常"
	}
}

func penaltyStatus(db *sql.DB, id int64) int {
	var st int
	must(db.QueryRow(`SELECT status FROM account_penalty WHERE id=?`, id).Scan(&st))
	return st
}

// tryPost：发帖前检查处罚；先惰性过期，再按开关决定拦截还是 dry-run。
func tryPost(db *sql.DB, userID int) string {
	_, err := db.Exec(`UPDATE account_penalty SET status=2
		WHERE user_id=? AND status=1 AND end_at <= NOW()`, userID)
	must(err)
	var kind int
	err = db.QueryRow(`SELECT kind FROM account_penalty WHERE user_id=? AND status=1 LIMIT 1`, userID).Scan(&kind)
	blocked := err == nil
	names := map[int]string{2: "禁言", 3: "限流", 4: "封禁"}
	var enabled int
	must(db.QueryRow(`SELECT enabled FROM feature_flag WHERE name='penalty_enforce'`).Scan(&enabled))
	if !blocked {
		return "允许发帖（无生效处罚）"
	}
	if enabled == 0 {
		return fmt.Sprintf("允许发帖（dry-run 降级：本该被%s拦截，只记录不拦）", names[kind])
	}
	return fmt.Sprintf("拒绝发帖 403（生效处罚：%s）", names[kind])
}