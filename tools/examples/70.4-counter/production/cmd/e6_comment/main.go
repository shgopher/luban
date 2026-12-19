// e6_comment: 评论表游标分页 vs OFFSET、软删计数（MySQL 8.4 / db=ch70_4）。
// 数据：21500 行——object 5001 有 1000 条顶级 + 500 条回复；另 100 个对象各 200 条顶级评论作噪声。
package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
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

const commentDDL = `CREATE TABLE IF NOT EXISTS comment (
  id          BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  object_id   BIGINT UNSIGNED NOT NULL,
  root_id     BIGINT UNSIGNED NOT NULL DEFAULT 0,
  parent_id   BIGINT UNSIGNED NOT NULL DEFAULT 0,
  user_id     BIGINT UNSIGNED NOT NULL,
  state       TINYINT NOT NULL DEFAULT 2,
  content     VARCHAR(2000) NOT NULL,
  reply_count INT NOT NULL DEFAULT 0,
  created_at  DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  seq         BIGINT UNSIGNED NOT NULL,
  KEY idx_object_cursor (object_id, root_id, state, created_at, seq)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`

func seed(db *sql.DB) {
	_, err := db.ExecContext(ctx, `DELETE FROM comment`)
	must(err)
	tx, err := db.BeginTx(ctx, nil)
	must(err)
	stmt, err := tx.PrepareContext(ctx,
		`INSERT INTO comment (object_id, root_id, parent_id, user_id, state, content, created_at, seq)
		 VALUES (?, ?, ?, ?, 2, ?, ?, ?)`)
	must(err)
	defer stmt.Close()
	base := time.Date(2026, 12, 18, 10, 0, 0, 0, time.Local)
	seq := int64(0)
	ins := func(obj, root, parent, uid uint64, ms int) int64 {
		seq++
		res, err := stmt.ExecContext(ctx, obj, root, parent, uid, fmt.Sprintf("comment-%d", seq),
			base.Add(time.Duration(ms)*time.Millisecond), seq)
		must(err)
		id, _ := res.LastInsertId()
		return id
	}
	for i := 0; i < 1000; i++ { // object 5001 的 1000 条顶级
		ins(5001, 0, 0, uint64(i%97+1), i*1000)
	}
	for i := 0; i < 500; i++ { // 第 1 条顶级评论下的 500 条回复
		ins(5001, 1, 1, uint64(i%97+1), i*1000+500)
	}
	for o := 0; o < 100; o++ { // 100 个对象的噪声，各 200 条
		for i := 0; i < 200; i++ {
			ins(uint64(5002+o), 0, 0, uint64(i%97+1), i*1000)
		}
	}
	must(tx.Commit())
}

func explain(db *sql.DB, label, q string) string {
	var plan string
	rows, err := db.QueryContext(ctx, "EXPLAIN ANALYZE "+q)
	must(err)
	defer rows.Close()
	var parts []string
	for rows.Next() {
		var line string
		must(rows.Scan(&line))
		parts = append(parts, line)
	}
	plan = strings.Join(parts, "\n")
	fmt.Printf("%s\n%s\n", label, plan)
	return plan
}

func main() {
	db, err := sql.Open("mysql", envOr("MYSQL_DSN", "root:root@tcp(127.0.0.1:13390)/ch70_4?parseTime=true&loc=Local&timeout=5s"))
	must(err)
	defer db.Close()
	must(db.PingContext(ctx))
	_, err = db.ExecContext(ctx, `DROP TABLE IF EXISTS comment`)
	must(err)
	_, err = db.ExecContext(ctx, commentDDL)
	must(err)
	seed(db)

	var total, noise int64
	db.QueryRowContext(ctx, `SELECT COUNT(*) FROM comment`).Scan(&total)
	db.QueryRowContext(ctx, `SELECT COUNT(*) FROM comment WHERE object_id <> 5001`).Scan(&noise)
	var ver string
	db.QueryRowContext(ctx, `SELECT VERSION()`).Scan(&ver)
	fmt.Printf("== 评论游标分页 vs OFFSET（MySQL %s / db=ch70_4 / 共 %d 行，其中噪声 %d 行）==\n\n", ver, total, noise)

	// OFFSET 900：同一 SQL 取第 901~920 条
	offsetQ := `SELECT id, root_id, user_id, content, created_at, seq
  FROM comment
 WHERE object_id = 5001 AND root_id = 0 AND state = 2
 ORDER BY created_at DESC, seq DESC
 LIMIT 20 OFFSET 900`
	explain(db, "[OFFSET 900]", offsetQ)
	offsetIDs := make([]int64, 0, 20)
	rows, err := db.QueryContext(ctx, offsetQ)
	must(err)
	for rows.Next() {
		var id, root, uid int64
		var content string
		var created time.Time
		var sq uint64
		must(rows.Scan(&id, &root, &uid, &content, &created, &sq))
		offsetIDs = append(offsetIDs, id)
	}
	rows.Close()
	fmt.Printf("OFFSET 900 返回 %d 行，首 id=%d 尾 id=%d\n\n", len(offsetIDs), offsetIDs[0], offsetIDs[len(offsetIDs)-1])

	// 取第 900 条（边界）的 (created_at, seq)
	var bCreated time.Time
	var bSeq uint64
	err = db.QueryRowContext(ctx, `SELECT created_at, seq FROM comment
 WHERE object_id=5001 AND root_id=0 AND state=2
 ORDER BY created_at DESC, seq DESC LIMIT 1 OFFSET 899`).Scan(&bCreated, &bSeq)
	must(err)
	ts := bCreated.Format("2006-01-02 15:04:05.000")
	cursorQ := fmt.Sprintf(`SELECT id, root_id, user_id, content, created_at, seq
  FROM comment
 WHERE object_id = 5001 AND root_id = 0 AND state = 2
   AND (created_at < '%s' OR (created_at = '%s' AND seq < %d))
 ORDER BY created_at DESC, seq DESC
 LIMIT 20`, ts, ts, bSeq)
	explain(db, fmt.Sprintf("[游标 (created_at, seq)，边界 %s / seq=%d]", ts, bSeq), cursorQ)
	cursorIDs := make([]int64, 0, 20)
	rows2, err := db.QueryContext(ctx, cursorQ)
	must(err)
	for rows2.Next() {
		var id, root, uid int64
		var content string
		var created time.Time
		var sq uint64
		must(rows2.Scan(&id, &root, &uid, &content, &created, &sq))
		cursorIDs = append(cursorIDs, id)
	}
	rows2.Close()
	same := len(offsetIDs) == len(cursorIDs)
	if same {
		for i := range offsetIDs {
			if offsetIDs[i] != cursorIDs[i] {
				same = false
				break
			}
		}
	}
	fmt.Printf("游标返回 %d 行，与 OFFSET 结果逐条一致=%v\n\n", len(cursorIDs), same)

	// 软删一条顶级评论（id=1，有 500 条回复）
	_, err = db.ExecContext(ctx, `UPDATE comment SET state=4 WHERE id=1`)
	must(err)
	var visibleTops, repliesStill, visibleAll int64
	db.QueryRowContext(ctx, `SELECT COUNT(*) FROM comment WHERE object_id=5001 AND root_id=0 AND state=2`).Scan(&visibleTops)
	db.QueryRowContext(ctx, `SELECT COUNT(*) FROM comment WHERE object_id=5001 AND root_id=1`).Scan(&repliesStill)
	db.QueryRowContext(ctx, `SELECT COUNT(*) FROM comment WHERE object_id=5001 AND state=2`).Scan(&visibleAll)
	fmt.Println("[软删 comment id=1（state 1→4）]")
	fmt.Printf("  可见顶级 state=2: %d（原 1000）\n", visibleTops)
	fmt.Printf("  它的回复仍在库里: %d\n", repliesStill)
	fmt.Printf("  object=5001 可见评论总数(state=2): %d\n", visibleAll)

	// 清理本轮数据
	_, _ = db.ExecContext(ctx, `DROP TABLE IF EXISTS comment`)
}