package main

import (
	"database/sql"
	"fmt"
	"os"
	"sort"
	"sync"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

type Event struct {
	ID, To, From, Type, Object string
	At                         time.Time
}

func schema(db *sql.DB) {
	stmts := []string{
		`DROP TABLE IF EXISTS notification_delivery_log`,
		`DROP TABLE IF EXISTS unread_counter`,
		`DROP TABLE IF EXISTS notification_inbox`,
		`DROP TABLE IF EXISTS notification_aggregate_actor`,
		`DROP TABLE IF EXISTS notification_aggregate`,
		`DROP TABLE IF EXISTS notification_event_dedup`,
		`CREATE TABLE notification_event_dedup (
			event_id VARCHAR(64) PRIMARY KEY,
			created_at DATETIME(3) NOT NULL
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE notification_aggregate (
			id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
			recipient_id VARCHAR(32) NOT NULL,
			type VARCHAR(16) NOT NULL,
			object_id VARCHAR(64) NOT NULL,
			window_start DATETIME NOT NULL,
			window_end DATETIME NOT NULL,
			deliver_at DATETIME NOT NULL,
			event_count INT NOT NULL DEFAULT 0,
			actor_count INT NOT NULL DEFAULT 0,
			title VARCHAR(200) NOT NULL DEFAULT '',
			status TINYINT NOT NULL DEFAULT 0,
			created_at DATETIME(3) NOT NULL,
			UNIQUE KEY uk_agg (recipient_id, type, object_id, window_start)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE notification_aggregate_actor (
			aggregate_id BIGINT UNSIGNED NOT NULL,
			actor_id VARCHAR(32) NOT NULL,
			event_cnt INT NOT NULL DEFAULT 0,
			PRIMARY KEY (aggregate_id, actor_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE notification_inbox (
			id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
			aggregate_id BIGINT UNSIGNED NOT NULL,
			recipient_id VARCHAR(32) NOT NULL,
			title VARCHAR(200) NOT NULL,
			read_at DATETIME NULL,
			created_at DATETIME(3) NOT NULL,
			UNIQUE KEY uk_aggregate (aggregate_id),
			KEY idx_recipient (recipient_id, id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE unread_counter (
			recipient_id VARCHAR(32) PRIMARY KEY,
			cnt INT NOT NULL DEFAULT 0
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE notification_delivery_log (
			id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
			aggregate_id BIGINT UNSIGNED NOT NULL,
			worker VARCHAR(16) NOT NULL,
			created_at DATETIME(3) NOT NULL,
			UNIQUE KEY uk_agg_log (aggregate_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	}
	for _, s := range stmts {
		_, err := db.Exec(s)
		must(err)
	}
}

func quietEnd(t time.Time) time.Time {
	if t.Hour() >= 23 {
		n := t.AddDate(0, 0, 1)
		return time.Date(n.Year(), n.Month(), n.Day(), 8, 0, 0, 0, t.Location())
	}
	if t.Hour() < 8 {
		return time.Date(t.Year(), t.Month(), t.Day(), 8, 0, 0, 0, t.Location())
	}
	return time.Time{}
}

func renderTitle(typ string, actors []string, actorCount, eventCount int) string {
	if typ == "like" {
		switch actorCount {
		case 1:
			return fmt.Sprintf("%s 赞了你的帖子", actors[0])
		case 2:
			return fmt.Sprintf("%s 和 %s 赞了你的帖子", actors[0], actors[1])
		default:
			return fmt.Sprintf("%s 等 %d 人赞了你的帖子", actors[0], actorCount)
		}
	}
	if typ == "comment" {
		if eventCount > 1 {
			return fmt.Sprintf("%s 评论了你的帖子（%d 条）", actors[0], eventCount)
		}
		return fmt.Sprintf("%s 评论了你的帖子", actors[0])
	}
	return fmt.Sprintf("%s 关注了你", actors[0])
}

// 写入一条互动事件：event_id 去重 + 窗口内聚合 + 按人去重计演员数
func ingest(db *sql.DB, ev Event) (string, error) {
	tx, err := db.Begin()
	if err != nil {
		return "", err
	}
	res, err := tx.Exec(`INSERT IGNORE INTO notification_event_dedup(event_id,created_at) VALUES(?,?)`, ev.ID, ev.At)
	if err != nil {
		_ = tx.Rollback()
		return "", err
	}
	if aff, _ := res.RowsAffected(); aff == 0 {
		_ = tx.Rollback()
		return "duplicate", nil
	}
	ws := ev.At.Truncate(10 * time.Minute)
	we := ws.Add(10 * time.Minute)
	deliverAt := we
	if q := quietEnd(ev.At); !q.IsZero() && q.After(deliverAt) {
		deliverAt = q
	}
	_, err = tx.Exec(`INSERT INTO notification_aggregate
		(recipient_id,type,object_id,window_start,window_end,deliver_at,event_count,created_at)
		VALUES(?,?,?,?,?,?,1,?)
		ON DUPLICATE KEY UPDATE event_count=event_count+1`,
		ev.To, ev.Type, ev.Object, ws, we, deliverAt, ev.At)
	if err != nil {
		_ = tx.Rollback()
		return "", err
	}
	var aggID int64
	err = tx.QueryRow(`SELECT id FROM notification_aggregate
		WHERE recipient_id=? AND type=? AND object_id=? AND window_start=? FOR UPDATE`,
		ev.To, ev.Type, ev.Object, ws).Scan(&aggID)
	if err != nil {
		_ = tx.Rollback()
		return "", err
	}
	_, err = tx.Exec(`INSERT INTO notification_aggregate_actor(aggregate_id,actor_id,event_cnt)
		VALUES(?,?,1) ON DUPLICATE KEY UPDATE event_cnt=event_cnt+1`, aggID, ev.From)
	if err != nil {
		_ = tx.Rollback()
		return "", err
	}
	rows, err := tx.Query(`SELECT actor_id FROM notification_aggregate_actor WHERE aggregate_id=? ORDER BY actor_id`, aggID)
	if err != nil {
		_ = tx.Rollback()
		return "", err
	}
	var actors []string
	for rows.Next() {
		var a string
		must(rows.Scan(&a))
		actors = append(actors, a)
	}
	rows.Close()
	var eventCount int
	must(tx.QueryRow(`SELECT event_count FROM notification_aggregate WHERE id=?`, aggID).Scan(&eventCount))
	title := renderTitle(ev.Type, actors, len(actors), eventCount)
	_, err = tx.Exec(`UPDATE notification_aggregate SET actor_count=?, title=? WHERE id=?`, len(actors), title, aggID)
	if err != nil {
		_ = tx.Rollback()
		return "", err
	}
	must(tx.Commit())
	return "accepted", nil
}

// 送达一条：条件更新 status=0 -> 1 看受影响行数，只有一个 worker 写 inbox、未读和日志
func deliverOne(db *sql.DB, aggID int64, now time.Time, worker string) (int, error) {
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	res, err := tx.Exec(`UPDATE notification_aggregate SET status=1 WHERE id=? AND status=0 AND deliver_at<=?`, aggID, now)
	if err != nil {
		_ = tx.Rollback()
		return 0, err
	}
	aff, _ := res.RowsAffected()
	if aff == 0 {
		_ = tx.Rollback()
		return 0, nil
	}
	var recipient, title string
	must(tx.QueryRow(`SELECT recipient_id,title FROM notification_aggregate WHERE id=?`, aggID).Scan(&recipient, &title))
	_, err = tx.Exec(`INSERT INTO notification_inbox(aggregate_id,recipient_id,title,created_at) VALUES(?,?,?,?)`, aggID, recipient, title, now)
	if err != nil {
		_ = tx.Rollback()
		return 0, err
	}
	_, err = tx.Exec(`INSERT INTO unread_counter(recipient_id,cnt) VALUES(?,1)
		ON DUPLICATE KEY UPDATE cnt=cnt+1`, recipient)
	if err != nil {
		_ = tx.Rollback()
		return 0, err
	}
	_, err = tx.Exec(`INSERT INTO notification_delivery_log(aggregate_id,worker,created_at) VALUES(?,?,?)`, aggID, worker, now)
	if err != nil {
		_ = tx.Rollback()
		return 0, err
	}
	must(tx.Commit())
	return 1, nil
}

func deliverDueAt(db *sql.DB, now time.Time, workers int) (int, error) {
	var wg sync.WaitGroup
	total := 0
	var mu sync.Mutex
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			rows, err := db.Query(`SELECT id FROM notification_aggregate WHERE status=0 AND deliver_at<=? ORDER BY id`, now)
			if err != nil {
				return
			}
			var ids []int64
			for rows.Next() {
				var id int64
				if rows.Scan(&id) == nil {
					ids = append(ids, id)
				}
			}
			rows.Close()
			for _, id := range ids {
				n, err := deliverOne(db, id, now, fmt.Sprintf("w%d", w))
				if err == nil && n == 1 {
					mu.Lock()
					total++
					mu.Unlock()
				}
			}
		}(w)
	}
	wg.Wait()
	return total, nil
}

func markRead(db *sql.DB, inboxID int64, now time.Time) (int, error) {
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	var recipient string
	err = tx.QueryRow(`SELECT recipient_id FROM notification_inbox WHERE id=?`, inboxID).Scan(&recipient)
	if err != nil {
		_ = tx.Rollback()
		return 0, err
	}
	res, err := tx.Exec(`UPDATE notification_inbox SET read_at=? WHERE id=? AND read_at IS NULL`, now, inboxID)
	if err != nil {
		_ = tx.Rollback()
		return 0, err
	}
	aff, _ := res.RowsAffected()
	if aff == 0 {
		_ = tx.Rollback()
		return 0, nil
	}
	_, err = tx.Exec(`UPDATE unread_counter SET cnt=cnt-1 WHERE recipient_id=? AND cnt>0`, recipient)
	if err != nil {
		_ = tx.Rollback()
		return 0, err
	}
	must(tx.Commit())
	return int(aff), nil
}

func main() {
	addr := os.Getenv("MYSQL_ADDR")
	if addr == "" {
		addr = "127.0.0.1:13397"
	}
	db, err := sql.Open("mysql", fmt.Sprintf("root:root@tcp(%s)/ch70_4?parseTime=true", addr))
	must(err)
	defer db.Close()
	must(db.Ping())
	schema(db)
	fmt.Println("== 0. 环境 ==")
	var ver string
	must(db.QueryRow("SELECT VERSION()").Scan(&ver))
	fmt.Printf("MySQL=%s db=ch70_4 表=notification_event_dedup/aggregate/aggregate_actor/inbox/unread_counter/delivery_log\n", ver)

	base := time.Date(2026, 12, 19, 10, 5, 0, 0, time.UTC)
	evs := []Event{
		{"e1", "u0", "u1", "like", "post100", base},
		{"e2", "u0", "u1", "like", "post100", base.Add(10 * time.Second)},
		{"e3", "u0", "u1", "like", "post100", base.Add(20 * time.Second)},
		{"e4", "u0", "u2", "like", "post100", base.Add(30 * time.Second)},
		{"e5", "u0", "u3", "like", "post100", base.Add(40 * time.Second)},
		{"e6", "u0", "u4", "comment", "post100", base.Add(50 * time.Second)},
		{"e7", "u0", "u4", "comment", "post100", base.Add(60 * time.Second)},
		{"e8", "u0", "u4", "comment", "post100", base.Add(70 * time.Second)},
		{"e9", "u0", "u5", "follow", "u0", base.Add(80 * time.Second)},
	}
	fmt.Println("\n== 1. 事件去重 + 窗口聚合（点赞 / 评论 / 关注） ==")
	accepted, dup := 0, 0
	for _, e := range evs {
		st, err := ingest(db, e)
		must(err)
		if st == "accepted" {
			accepted++
		}
	}
	st, err := ingest(db, evs[2])
	must(err)
	if st == "duplicate" {
		dup++
	}
	fmt.Printf("9 条原始事件 + 1 条重放：接受=%d 去重=%d\n", accepted, dup)
	rows, _ := db.Query(`SELECT type,event_count,actor_count,title,status FROM notification_aggregate ORDER BY id`)
	for rows.Next() {
		var t, title string
		var ec, ac, st int
		must(rows.Scan(&t, &ec, &ac, &title, &st))
		fmt.Printf("聚合 type=%s events=%d 演员数(按人去重)=%d title=%q status=%d\n", t, ec, ac, title, st)
	}
	rows.Close()
	var u1cnt int
	must(db.QueryRow(`SELECT event_cnt FROM notification_aggregate_actor a JOIN notification_aggregate g ON g.id=a.aggregate_id WHERE g.type='like' AND a.actor_id='u1'`).Scan(&u1cnt))
	fmt.Printf("同一人 u1 点赞 3 个事件：actor 行只 1 行，event_cnt=%d，演员数仍按 3 人算\n", u1cnt)

	fmt.Println("\n== 2. 窗口结束前不送达；到点 10 个 worker 并发只送达一次 ==")
	before, _ := deliverDueAt(db, base.Add(4*time.Minute), 10)
	at, _ := deliverDueAt(db, base.Add(5*time.Minute), 10)
	fmt.Printf("窗口结束前送达=%d 到点 10 并发扫描送达=%d\n", before, at)
	var delivered, inboxCnt, logCnt, unread int
	must(db.QueryRow(`SELECT COUNT(*) FROM notification_aggregate WHERE status=1`).Scan(&delivered))
	must(db.QueryRow(`SELECT COUNT(*) FROM notification_inbox`).Scan(&inboxCnt))
	must(db.QueryRow(`SELECT COUNT(*) FROM notification_delivery_log`).Scan(&logCnt))
	must(db.QueryRow(`SELECT cnt FROM unread_counter WHERE recipient_id='u0'`).Scan(&unread))
	fmt.Printf("聚合已送达=%d 收件箱=%d 推送日志=%d 未读=%d\n", delivered, inboxCnt, logCnt, unread)
	irows, _ := db.Query(`SELECT id,title FROM notification_inbox WHERE recipient_id='u0' ORDER BY id`)
	for irows.Next() {
		var id int64
		var title string
		must(irows.Scan(&id, &title))
		fmt.Printf("inbox#%d %s\n", id, title)
	}
	irows.Close()

	fmt.Println("\n== 3. 拉取列表后标记已读：未读只减一次 ==")
	r1, _ := markRead(db, 1, base.Add(6*time.Minute))
	r2, _ := markRead(db, 1, base.Add(7*time.Minute))
	must(db.QueryRow(`SELECT cnt FROM unread_counter WHERE recipient_id='u0'`).Scan(&unread))
	fmt.Printf("第一次已读 affected=%d 第二次已读 affected=%d 未读=%d\n", r1, r2, unread)

	fmt.Println("\n== 4. 静默时段 23:00-08:00：合并到次日 08:00 送达 ==")
	night := time.Date(2026, 12, 19, 23, 30, 0, 0, time.UTC)
	_, err = ingest(db, Event{"e10", "u0", "u6", "follow", "u0", night})
	must(err)
	var deliverAt time.Time
	must(db.QueryRow(`SELECT deliver_at FROM notification_aggregate WHERE type='follow' AND recipient_id='u0' ORDER BY id DESC LIMIT 1`).Scan(&deliverAt))
	fmt.Printf("静默事件 deliver_at=%s\n", deliverAt.Format("2006-01-02 15:04"))
	qb, _ := deliverDueAt(db, night.Add(11*time.Minute), 10)
	qa, _ := deliverDueAt(db, time.Date(2026, 12, 20, 8, 0, 0, 0, time.UTC), 10)
	must(db.QueryRow(`SELECT cnt FROM unread_counter WHERE recipient_id='u0'`).Scan(&unread))
	var totalLog int
	must(db.QueryRow(`SELECT COUNT(*) FROM notification_delivery_log`).Scan(&totalLog))
	fmt.Printf("23:41 送达=%d 次日 08:00 送达=%d 未读=%d 推送日志总数=%d\n", qb, qa, unread, totalLog)

	fmt.Println("\n== 5. 汇总：原始 10 条事件（含重放），实际推送 4 次 ==")
	var evTotal, aggTotal int
	must(db.QueryRow(`SELECT COUNT(*) FROM notification_event_dedup`).Scan(&evTotal))
	must(db.QueryRow(`SELECT COUNT(*) FROM notification_aggregate`).Scan(&aggTotal))
	fmt.Printf("去重表事件=%d 接受事件=%d 聚合行=%d 推送=%d\n", evTotal, evTotal-dup, aggTotal, totalLog)
	// 补充输出可读的演员分布
	arows, _ := db.Query(`SELECT g.type, a.actor_id, a.event_cnt FROM notification_aggregate_actor a JOIN notification_aggregate g ON g.id=a.aggregate_id ORDER BY g.id, a.actor_id`)
	var lines []string
	for arows.Next() {
		var t, actor string
		var cnt int
		must(arows.Scan(&t, &actor, &cnt))
		lines = append(lines, fmt.Sprintf("%s:%s(%d)", t, actor, cnt))
	}
	arows.Close()
	sort.Strings(lines)
	fmt.Printf("演员明细 %v\n", lines)
}
