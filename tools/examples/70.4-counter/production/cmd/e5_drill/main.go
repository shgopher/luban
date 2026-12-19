// e5_drill: 两条真实失败路径 + 三条可退演练（MySQL 8.4 / Redis 8.10）。
// 运行：go run ./cmd/e5_drill（REDIS_ADDR / MYSQL_DSN 可用环境变量覆盖）
package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"sort"

	_ "github.com/go-sql-driver/mysql"
	"github.com/redis/go-redis/v9"
)

var ctx = context.Background()

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func setup(db *sql.DB) {
	for _, q := range []string{
		`CREATE TABLE IF NOT EXISTS like_state (
			id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
			user_id BIGINT UNSIGNED NOT NULL,
			object_id BIGINT UNSIGNED NOT NULL,
			object_type TINYINT NOT NULL DEFAULT 1,
			action TINYINT NOT NULL DEFAULT 1,
			state TINYINT NOT NULL DEFAULT 1,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			UNIQUE KEY uk_user_object_action (user_id, object_id, object_type, action),
			KEY idx_object_state (object_id, object_type, state)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS like_counter (
			object_id BIGINT UNSIGNED NOT NULL,
			object_type TINYINT NOT NULL DEFAULT 1,
			cnt BIGINT NOT NULL DEFAULT 0,
			PRIMARY KEY (object_id, object_type)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			must(err)
		}
	}
}

func reset(db *sql.DB, rdb *redis.Client) {
	must(rdb.FlushDB(ctx).Err())
	for _, q := range []string{`DELETE FROM like_state`, `DELETE FROM like_counter`} {
		_, err := db.ExecContext(ctx, q)
		must(err)
	}
}

func seedCounter(db *sql.DB, oid uint64) {
	_, err := db.ExecContext(ctx,
		`INSERT INTO like_counter (object_id, cnt) VALUES (?, 0)
		 ON DUPLICATE KEY UPDATE cnt = 0`, oid)
	must(err)
}

// 正确版点赞：唯一键 + ON DUPLICATE KEY UPDATE，affected rows = 1/2 才动计数
func goodLike(db *sql.DB, uid, oid uint64) (int64, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`INSERT INTO like_state (user_id, object_id, object_type, action, state)
		 VALUES (?, ?, 1, 1, 1)
		 ON DUPLICATE KEY UPDATE
		   updated_at = IF(state = 0, CURRENT_TIMESTAMP, updated_at),
		   state = 1`, uid, oid)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	if n == 1 || n == 2 {
		if _, err := tx.ExecContext(ctx,
			`UPDATE like_counter SET cnt = cnt + 1 WHERE object_id = ? AND object_type = 1`, oid); err != nil {
			return n, err
		}
	}
	return n, tx.Commit()
}

func goodUnlike(db *sql.DB, uid, oid uint64) (int64, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`UPDATE like_state SET state = 0
		  WHERE user_id=? AND object_id=? AND object_type=1 AND action=1 AND state=1`, uid, oid)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	if n == 1 {
		if _, err := tx.ExecContext(ctx,
			`UPDATE like_counter SET cnt = cnt - 1
			  WHERE object_id=? AND object_type=1 AND cnt > 0`, oid); err != nil {
			return n, err
		}
	}
	return n, tx.Commit()
}

func readLike(db *sql.DB, oid uint64) (rows, state, cnt int64) {
	db.QueryRowContext(ctx, `SELECT COUNT(*) FROM like_state WHERE object_id=?`, oid).Scan(&rows)
	db.QueryRowContext(ctx, `SELECT COALESCE(MAX(state), -1) FROM like_state WHERE object_id=?`, oid).Scan(&state)
	db.QueryRowContext(ctx, `SELECT COALESCE(MAX(cnt), -1) FROM like_counter WHERE object_id=?`, oid).Scan(&cnt)
	return
}

func main() {
	db, err := sql.Open("mysql", envOr("MYSQL_DSN", "root:root@tcp(127.0.0.1:13390)/ch70_4?parseTime=true&loc=Local&timeout=5s"))
	must(err)
	defer db.Close()
	must(db.PingContext(ctx))
	setup(db)

	rdb := redis.NewClient(&redis.Options{Addr: envOr("REDIS_ADDR", "127.0.0.1:16394")})
	defer rdb.Close()
	must(rdb.Ping(ctx).Err())

	fmt.Println("== 失败路径与可退演练（MySQL 8.4 / Redis 8.10 / db=ch70_4）==")

	// ---------- 失败路径 1：取消赞后重新点赞走 INSERT IGNORE ----------
	reset(db, rdb)
	seedCounter(db, 4001)
	goodLike(db, 7, 4001)
	_, state1, cnt1 := readLike(db, 4001)
	goodUnlike(db, 7, 4001)
	_, state2, cnt2 := readLike(db, 4001)
	res, err := db.ExecContext(ctx,
		`INSERT IGNORE INTO like_state (user_id, object_id, object_type, action, state)
		 VALUES (7, 4001, 1, 1, 1)`)
	must(err)
	aff, _ := res.RowsAffected()
	_, state3, cnt3 := readLike(db, 4001)
	fmt.Println("\n[失败路径 1] 取消赞后用 INSERT IGNORE 重新点赞，object=4001，user=7")
	fmt.Printf("  like     state=%d cnt=%d\n", state1, cnt1)
	fmt.Printf("  unlike   state=%d cnt=%d\n", state2, cnt2)
	fmt.Printf("  re-like  INSERT IGNORE affected=%d → state=%d cnt=%d（用户看到「点了没反应」）\n", aff, state3, cnt3)
	n, err := goodLike(db, 7, 4001)
	must(err)
	_, state4, cnt4 := readLike(db, 4001)
	fmt.Printf("  修复：ON DUPLICATE KEY UPDATE affected=%d → state=%d cnt=%d\n", n, state4, cnt4)

	// ---------- 失败路径 2：计数漂移（丢事件/写错）后按状态表重建 ----------
	reset(db, rdb)
	seedCounter(db, 4002)
	for u := uint64(1); u <= 5; u++ {
		_, err := goodLike(db, u, 4002)
		must(err)
		rdb.SetBit(ctx, "like:bitmap:1:4002", int64(u), 1)
		rdb.Set(ctx, "cnt:obj:4002", 5, 0)
	}
	// 模拟事故：DB 计数被重复事件多加了 3，Redis 计数被写坏成 99
	_, err = db.ExecContext(ctx, `UPDATE like_counter SET cnt = 8 WHERE object_id = 4002`)
	must(err)
	rdb.Set(ctx, "cnt:obj:4002", 99, 0)
	var dbCnt, stateCnt int64
	db.QueryRowContext(ctx, `SELECT cnt FROM like_counter WHERE object_id=4002`).Scan(&dbCnt)
	db.QueryRowContext(ctx, `SELECT COUNT(*) FROM like_state WHERE object_id=4002 AND object_type=1 AND state=1`).Scan(&stateCnt)
	redisCnt, _ := rdb.Get(ctx, "cnt:obj:4002").Int64()
	fmt.Println("\n[失败路径 2] 计数漂移与重建，object=4002（5 个真实点赞）")
	fmt.Printf("  漂移后：like_counter.cnt=%d  状态表 COUNT(*)=%d  差=%d  Redis cnt=%d\n", dbCnt, stateCnt, dbCnt-stateCnt, redisCnt)
	_, err = db.ExecContext(ctx, `UPDATE like_counter SET cnt = (
		SELECT COUNT(*) FROM like_state
		 WHERE object_id=4002 AND object_type=1 AND state=1)
	 WHERE object_id=4002 AND object_type=1`)
	must(err)
	// 重建 Redis：位图清零后按状态表重放，再按 BITCOUNT 写回计数
	must(rdb.Del(ctx, "like:bitmap:1:4002", "cnt:obj:4002").Err())
	rows, err := db.QueryContext(ctx,
		`SELECT user_id FROM like_state WHERE object_id=4002 AND object_type=1 AND state=1 ORDER BY user_id`)
	must(err)
	var uids []int64
	for rows.Next() {
		var uid int64
		must(rows.Scan(&uid))
		uids = append(uids, uid)
	}
	rows.Close()
	sort.Slice(uids, func(i, j int) bool { return uids[i] < uids[j] })
	for i, uid := range uids {
		rdb.SetBit(ctx, "like:bitmap:1:4002", uid, 1)
		if (i+1)%1000 == 0 {
			// 小批量只是演示；生产用 pipeline
		}
	}
	rebuiltBitmap, _ := rdb.BitCount(ctx, "like:bitmap:1:4002", nil).Result()
	rdb.Set(ctx, "cnt:obj:4002", rebuiltBitmap, 0)
	db.QueryRowContext(ctx, `SELECT cnt FROM like_counter WHERE object_id=4002`).Scan(&dbCnt)
	redisCnt, _ = rdb.Get(ctx, "cnt:obj:4002").Int64()
	fmt.Printf("  重建后：like_counter.cnt=%d  状态表 COUNT(*)=%d  差=%d  Redis BITCOUNT=%d cnt=%d\n",
		dbCnt, stateCnt, dbCnt-stateCnt, rebuiltBitmap, redisCnt)

	// ---------- 可退：三条退路 ----------
	rdb.Set(ctx, "feature:like:enabled", "0", 0)
	enabled, _ := rdb.Get(ctx, "feature:like:enabled").Result()
	_, st, ct := readLike(db, 4002)
	fmt.Println("\n[可退] feature:like:enabled=0 → POST /like 返回 403「点赞暂时关闭」；状态保留")
	fmt.Printf("  enabled=%s  like_state.state=%d  like_counter.cnt=%d（数据不动）\n", enabled, st, ct)

	rdb.Set(ctx, "feature:like:counter_mode", "db", 0)
	rdb.Del(ctx, "cnt:obj:4002")
	mode, _ := rdb.Get(ctx, "feature:like:counter_mode").Result()
	showCnt := int64(-1)
	if mode == "db" {
		db.QueryRowContext(ctx, `SELECT cnt FROM like_counter WHERE object_id=4002`).Scan(&showCnt)
	} else if v, err := rdb.Get(ctx, "cnt:obj:4002").Int64(); err == nil {
		showCnt = v
	}
	fmt.Printf("  feature:like:counter_mode=%s（Redis 计数缺失）→ 读 like_counter.cnt=%d\n", mode, showCnt)

	rdb.Set(ctx, "feature:like:counter_mode", "redis", 0)
	rdb.Set(ctx, "feature:like:counter_visible", "0", 0)
	visible, _ := rdb.Get(ctx, "feature:like:counter_visible").Result()
	fmt.Printf("  feature:like:counter_visible=%s → API 返回 {\"liked\":true,\"count\":null}（只显示已赞/未赞）\n", visible)

	// 恢复默认并清理本轮数据
	rdb.Del(ctx, "feature:like:enabled", "feature:like:counter_mode", "feature:like:counter_visible")
	reset(db, rdb)
}