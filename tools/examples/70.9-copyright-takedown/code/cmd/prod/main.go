// 生产版：MySQL 8.4.3 跑通版权登记、侵权投诉通知—反通知、到期下架与水印溯源。
// 运行：MYSQL_ADDR=127.0.0.1:13397 go run ./cmd/prod
package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"unicode"

	_ "github.com/go-sql-driver/mysql"
)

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

func norm(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func fp(s string) string {
	h := sha256.Sum256([]byte(norm(s)))
	return hex.EncodeToString(h[:])[:12]
}

func main() {
	dsn := "root:root@tcp(" + envOr("MYSQL_ADDR", "127.0.0.1:13397") + ")/ch70_10?parseTime=true&loc=Local&charset=utf8mb4"
	db, err := sql.Open("mysql", dsn)
	must(err)
	defer db.Close()
	must(db.Ping())
	setup(db)

	fmt.Println("== 1. 版权登记与指纹撞库（标题 vs 正文归一）==")
	aliceBody := "原创摄影教程：光圈、快门与感光度"
	bobTitle := "转载：摄影教程"
	bobBody := "原创摄影教程：光圈，快门与感光度！"
	fmt.Printf("  登记 content=1 owner=401 指纹=%s\n", fp(aliceBody))
	fmt.Printf("  按标题算指纹：content2=%s vs content1=%s 命中=%v\n", fp(bobTitle), fp("原创摄影教程：光圈、快门与感光度"), fp(bobTitle) == fp(aliceBody))
	hit, ok := fp(aliceBody) == fp(bobBody), fp(aliceBody) == fp(bobBody)
	_ = ok
	var ownerID, originContent int64
	must(db.QueryRow(`SELECT owner_id, content_id FROM copyright_registry WHERE fingerprint=?`, fp(bobBody)).Scan(&ownerID, &originContent))
	fmt.Printf("  按正文归一算指纹：content2=%s 命中=%v 原登记 content=%d owner=%d\n", fp(bobBody), hit, originContent, ownerID)
	_, err = db.Exec(`INSERT INTO copyright_registry(content_id, owner_id, fingerprint) VALUES (2, 402, ?)`, fp(bobBody))
	if err != nil && strings.Contains(err.Error(), "Duplicate") {
		fmt.Printf("  尝试为 content2 登记同一指纹：被唯一约束拒绝（Duplicate entry）\n")
	} else if err == nil {
		fmt.Printf("  ERROR: 重复指纹竟然登记成功\n")
	}

	fmt.Println("\n== 2. 侵权投诉 → 通知（48h 反通知窗口）→ 反通知通过恢复 ==")
	c1 := createComplaint(db, 2, 401, "盗用原创摄影教程", 48)
	var st, deadlineHours, contentState int
	must(db.QueryRow(`SELECT status, TIMESTAMPDIFF(HOUR, NOW(), deadline_at) FROM infringement_complaint WHERE id=?`, c1).Scan(&st, &deadlineHours))
	must(db.QueryRow(`SELECT state FROM content_item WHERE id=2`).Scan(&contentState))
	fmt.Printf("  投诉#%d 受理并通知：status=%d(1=已通知) 距截止=%d 小时 content2.state=%d(1=在线)\n", c1, st, deadlineHours, contentState)
	n := sweepExpired(db)
	fmt.Printf("  截止前扫描到期投诉：下架 %d 条，content2.state=%d（反通知窗口内不下架）\n", n, getContentState(db, 2))

	counterID := createCounter(db, c1, 402, "附授权合同编号 L-2026-88")
	var wins int32
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, err := resolveCounter(db, counterID, true)
			if err != nil {
				panic(err)
			}
			if ok {
				atomic.AddInt32(&wins, 1)
			}
		}()
	}
	wg.Wait()
	var counterStatus, c1Status, restoreLogs int
	must(db.QueryRow(`SELECT status FROM counter_notice WHERE id=?`, counterID).Scan(&counterStatus))
	must(db.QueryRow(`SELECT status FROM infringement_complaint WHERE id=?`, c1).Scan(&c1Status))
	must(db.QueryRow(`SELECT COUNT(*) FROM disposition_log WHERE complaint_id=? AND action='restore'`, c1).Scan(&restoreLogs))
	fmt.Printf("  10 个并发通过反通知：成功=%d 次，counter.status=%d(1=通过)，投诉#%d.status=%d(3=已恢复)，restore 日志=%d 条，content2.state=%d\n",
		wins, counterStatus, c1, c1Status, restoreLogs, getContentState(db, 2))

	fmt.Println("\n== 3. 没有反通知：截止后自动下架 ==")
	c2 := createComplaint(db, 4, 401, "搬运原创教程", 48)
	must(db.QueryRow(`SELECT status FROM infringement_complaint WHERE id=?`, c2).Scan(&st))
	fmt.Printf("  投诉#%d 通知后：status=%d，content4.state=%d，截止前扫描下架=%d 条\n", c2, st, getContentState(db, 4), sweepExpired(db))
	_, err = db.Exec(`UPDATE infringement_complaint SET deadline_at=DATE_SUB(NOW(), INTERVAL 1 MINUTE) WHERE id=?`, c2)
	must(err)
	n = sweepExpired(db)
	var c2Status, takedownLogs int
	must(db.QueryRow(`SELECT status FROM infringement_complaint WHERE id=?`, c2).Scan(&c2Status))
	must(db.QueryRow(`SELECT COUNT(*) FROM disposition_log WHERE complaint_id=? AND action='takedown'`, c2).Scan(&takedownLogs))
	fmt.Printf("  把截止时间改到 1 分钟前再扫描：到期下架 %d 条，投诉#%d.status=%d(2=已下架)，content4.state=%d(2=已下架)，takedown 日志=%d 条\n",
		n, c2, c2Status, getContentState(db, 4), takedownLogs)

	fmt.Println("\n== 4. 水印溯源：共享内容水印 vs 一人一码 ==")
	code402 := issueWatermark(db, 1, 402)
	code403 := issueWatermark(db, 1, 403)
	traceUID, traceCID := traceWatermark(db, code402)
	var candidates int
	must(db.QueryRow(`SELECT COUNT(DISTINCT user_id) FROM watermark_code WHERE content_id=1`).Scan(&candidates))
	fmt.Printf("  共享水印 wm:content:1 命中 %d 个用户，无法唯一定位\n", candidates)
	fmt.Printf("  泄露图水印=%s → 溯源 user=%d content=%d（另一用户 code=%s）\n", code402, traceUID, traceCID, code403)

	fmt.Println("\n== 5. 可退与处置日志：反通知通过恢复在线，全程可追溯 ==")
	rows, err := db.Query(`SELECT complaint_id, content_id, action, operator FROM disposition_log ORDER BY id`)
	must(err)
	for rows.Next() {
		var cid, contentID int64
		var action, operator string
		must(rows.Scan(&cid, &contentID, &action, &operator))
		fmt.Printf("  log complaint=%d content=%d action=%-8s operator=%s\n", cid, contentID, action, operator)
	}
	rows.Close()
	fmt.Printf("  当前内容状态：content1=%d content2=%d content3=%d content4=%d（1=在线 2=已下架）\n",
		getContentState(db, 1), getContentState(db, 2), getContentState(db, 3), getContentState(db, 4))
}

func setup(db *sql.DB) {
	ddl := []string{
		`DROP TABLE IF EXISTS watermark_code, disposition_log, counter_notice, infringement_complaint, copyright_registry, content_item`,
		`CREATE TABLE content_item (
			id BIGINT PRIMARY KEY, author_id BIGINT NOT NULL, title VARCHAR(128) NOT NULL,
			body TEXT NOT NULL, state TINYINT NOT NULL DEFAULT 1
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE copyright_registry (
			id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY, content_id BIGINT NOT NULL,
			owner_id BIGINT NOT NULL, fingerprint VARCHAR(64) NOT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE KEY uk_content (content_id), UNIQUE KEY uk_fp (fingerprint)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE infringement_complaint (
			id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY, content_id BIGINT NOT NULL,
			complainant_id BIGINT NOT NULL, claim VARCHAR(200) NOT NULL,
			status TINYINT NOT NULL DEFAULT 0, notice_at DATETIME NULL, deadline_at DATETIME NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE counter_notice (
			id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY, complaint_id BIGINT NOT NULL,
			user_id BIGINT NOT NULL, evidence VARCHAR(200) NOT NULL,
			status TINYINT NOT NULL DEFAULT 0, created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE KEY uk_complaint (complaint_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE disposition_log (
			id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY, complaint_id BIGINT NOT NULL,
			content_id BIGINT NOT NULL, action VARCHAR(32) NOT NULL, operator VARCHAR(32) NOT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE watermark_code (
			code VARCHAR(32) PRIMARY KEY, content_id BIGINT NOT NULL, user_id BIGINT NOT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	}
	for _, s := range ddl {
		_, err := db.Exec(s)
		must(err)
	}
	aliceBody := "原创摄影教程：光圈、快门与感光度"
	bobBody := "原创摄影教程：光圈，快门与感光度！"
	must(insertContent(db, 1, 401, "原创摄影教程：光圈、快门与感光度", aliceBody))
	must(insertContent(db, 2, 402, "转载：摄影教程", bobBody))
	must(insertContent(db, 3, 403, "我的旅行vlog", "周末去了海边拍日落"))
	must(insertContent(db, 4, 404, "搬运：摄影教程完整版", aliceBody))
	_, err := db.Exec(`INSERT INTO copyright_registry(content_id, owner_id, fingerprint) VALUES (1, 401, ?)`, fp(aliceBody))
	must(err)
}

func insertContent(db *sql.DB, id, author int, title, body string) error {
	_, err := db.Exec(`INSERT INTO content_item(id, author_id, title, body, state) VALUES (?,?,?,?,1)`, id, author, title, body)
	return err
}

func createComplaint(db *sql.DB, contentID, complainant int, claim string, hours int) int64 {
	res, err := db.Exec(`INSERT INTO infringement_complaint(content_id, complainant_id, claim, status) VALUES (?,?,?,0)`,
		contentID, complainant, claim)
	must(err)
	id, _ := res.LastInsertId()
	tx, err := db.Begin()
	must(err)
	defer tx.Rollback()
	res, err = tx.Exec(`UPDATE infringement_complaint SET status=1, notice_at=NOW(),
		deadline_at=DATE_ADD(NOW(), INTERVAL ? HOUR) WHERE id=? AND status=0`, hours, id)
	must(err)
	if n, _ := res.RowsAffected(); n != 1 {
		panic("complaint state changed")
	}
	_, err = tx.Exec(`INSERT INTO disposition_log(complaint_id, content_id, action, operator) VALUES (?,?,'notice','platform')`,
		id, contentID)
	must(err)
	must(tx.Commit())
	return id
}

func createCounter(db *sql.DB, complaintID int64, userID int, evidence string) int64 {
	res, err := db.Exec(`INSERT INTO counter_notice(complaint_id, user_id, evidence, status) VALUES (?,?,?,0)`,
		complaintID, userID, evidence)
	must(err)
	id, _ := res.LastInsertId()
	return id
}

// resolveCounter：条件更新保证并发请求里只有一次反通知生效。
func resolveCounter(db *sql.DB, counterID int64, accept bool) (bool, error) {
	tx, err := db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`UPDATE counter_notice SET status=? WHERE id=? AND status=0`, boolToInt(accept), counterID)
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return false, nil
	}
	if !accept {
		if err := tx.Commit(); err != nil {
			return false, err
		}
		return true, nil
	}
	var complaintID, contentID int64
	if err := tx.QueryRow(`SELECT c.id, c.content_id FROM infringement_complaint c WHERE c.id=
		(SELECT complaint_id FROM counter_notice WHERE id=?)`, counterID).Scan(&complaintID, &contentID); err != nil {
		return false, err
	}
	res, err = tx.Exec(`UPDATE infringement_complaint SET status=3 WHERE id=? AND status=1`, complaintID)
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return false, nil
	}
	_, err = tx.Exec(`UPDATE content_item SET state=1 WHERE id=?`, contentID)
	if err != nil {
		return false, err
	}
	_, err = tx.Exec(`INSERT INTO disposition_log(complaint_id, content_id, action, operator) VALUES (?,?,'restore','reviewer')`,
		complaintID, contentID)
	if err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 2
}

// sweepExpired：扫描超过反通知截止时间仍处于「已通知」的投诉并下架。
func sweepExpired(db *sql.DB) int {
	rows, err := db.Query(`SELECT id, content_id FROM infringement_complaint
		WHERE status=1 AND deadline_at <= NOW()`)
	must(err)
	type item struct{ cid, contentID int64 }
	var list []item
	for rows.Next() {
		var it item
		must(rows.Scan(&it.cid, &it.contentID))
		list = append(list, it)
	}
	rows.Close()
	n := 0
	for _, it := range list {
		tx, err := db.Begin()
		must(err)
		res, err := tx.Exec(`UPDATE infringement_complaint SET status=2
			WHERE id=? AND status=1 AND deadline_at <= NOW()`, it.cid)
		must(err)
		if aff, _ := res.RowsAffected(); aff == 1 {
			_, err = tx.Exec(`UPDATE content_item SET state=2 WHERE id=?`, it.contentID)
			must(err)
			_, err = tx.Exec(`INSERT INTO disposition_log(complaint_id, content_id, action, operator)
				VALUES (?,?,'takedown','system')`, it.cid, it.contentID)
			must(err)
			n++
		}
		must(tx.Commit())
	}
	return n
}

func getContentState(db *sql.DB, id int64) int {
	var st int
	must(db.QueryRow(`SELECT state FROM content_item WHERE id=?`, id).Scan(&st))
	return st
}

func issueWatermark(db *sql.DB, contentID, userID int64) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%d:%d:luban-salt", contentID, userID)))
	code := hex.EncodeToString(sum[:])[:12]
	_, err := db.Exec(`INSERT INTO watermark_code(code, content_id, user_id) VALUES (?,?,?)`, code, contentID, userID)
	must(err)
	return code
}

func traceWatermark(db *sql.DB, code string) (int64, int64) {
	var uid, cid int64
	must(db.QueryRow(`SELECT user_id, content_id FROM watermark_code WHERE code=?`, code).Scan(&uid, &cid))
	return uid, cid
}