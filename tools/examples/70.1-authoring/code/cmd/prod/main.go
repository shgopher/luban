package main

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

var ErrVersionConflict = errors.New("version conflict")
var ErrAIImmutable = errors.New("AI 标识不可修改或清除")

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func schema(db *sql.DB) {
	stmts := []string{
		`DROP TABLE IF EXISTS content_version`,
		`DROP TABLE IF EXISTS publish_event`,
		`DROP TABLE IF EXISTS author_content`,
		`CREATE TABLE author_content (
			id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
			author_id BIGINT NOT NULL,
			title VARCHAR(200) NOT NULL,
			body TEXT NOT NULL,
			status TINYINT NOT NULL DEFAULT 0,
			visibility VARCHAR(16) NOT NULL DEFAULT 'private',
			version INT NOT NULL DEFAULT 1,
			ai_generated TINYINT NOT NULL DEFAULT 0,
			ai_label VARCHAR(32) NOT NULL DEFAULT '',
			publish_at DATETIME NULL,
			updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE content_version (
			id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
			content_id BIGINT NOT NULL,
			version INT NOT NULL,
			title VARCHAR(200) NOT NULL,
			body TEXT NOT NULL,
			created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
			UNIQUE KEY uk_content_version (content_id, version)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE publish_event (
			id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
			content_id BIGINT NOT NULL,
			action VARCHAR(32) NOT NULL,
			created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	}
	for _, s := range stmts {
		_, err := db.Exec(s)
		must(err)
	}
}

// 创建草稿：AI 标识由服务端按 aiGenerated 强制写入，客户端无法传空绕过
func createDraft(db *sql.DB, author int, title, body string, status int, publishOffsetSec *int, aiGenerated bool) int64 {
	label := ""
	if aiGenerated {
		label = "AI生成内容"
	}
	tx, err := db.Begin()
	must(err)
	var publishAt interface{}
	if publishOffsetSec != nil {
		publishAt = time.Now().Add(time.Duration(*publishOffsetSec) * time.Second)
	}
	res, err := tx.Exec(`INSERT INTO author_content(author_id,title,body,status,visibility,version,ai_generated,ai_label,publish_at)
		VALUES(?,?,?,?, 'private', 1, ?, ?, ?)`, author, title, body, status, aiGenerated, label, publishAt)
	must(err)
	id, _ := res.LastInsertId()
	_, err = tx.Exec(`INSERT INTO content_version(content_id,version,title,body) VALUES(?,1,?,?)`, id, title, body)
	must(err)
	must(tx.Commit())
	return id
}

// 乐观锁编辑：条件更新 version=? 成功才插新版本；已发布内容编辑后转修改待审并设私密
func editContent(db *sql.DB, id int64, expectedVersion int, title, body string) (int, error) {
	tx, err := db.Begin()
	must(err)
	// 注意：MySQL 单表 UPDATE 的 SET 从左到右求值，visibility 必须写在 status 前面，
	// 否则 status 先被改成 4，后面的 CASE WHEN status=2 就永远不成立。
	res, err := tx.Exec(`UPDATE author_content
		SET title=?, body=?, version=version+1,
		    visibility=CASE WHEN status=2 THEN 'private' ELSE visibility END,
		    status=CASE WHEN status=2 THEN 4 ELSE status END
		WHERE id=? AND version=? AND status IN (0,1,2,4)`, title, body, id, expectedVersion)
	must(err)
	aff, _ := res.RowsAffected()
	if aff == 0 {
		_ = tx.Rollback()
		return 0, ErrVersionConflict
	}
	_, err = tx.Exec(`INSERT INTO content_version(content_id,version,title,body) VALUES(?,?,?,?)`,
		id, expectedVersion+1, title, body)
	if err != nil {
		_ = tx.Rollback()
		return 0, err
	}
	must(tx.Commit())
	return expectedVersion + 1, nil
}

// 定时发布扫描：条件更新 WHERE status=1 AND publish_at<=NOW()，并发只有一条生效
func publishDue(db *sql.DB, id int64) (int, error) {
	tx, err := db.Begin()
	must(err)
	res, err := tx.Exec(`UPDATE author_content SET status=2, visibility='public'
		WHERE id=? AND status=1 AND publish_at<=NOW()`, id)
	must(err)
	aff, _ := res.RowsAffected()
	if aff == 0 {
		_ = tx.Rollback()
		return 0, nil
	}
	_, err = tx.Exec(`INSERT INTO publish_event(content_id,action) VALUES(?, 'publish_scheduled')`, id)
	must(err)
	must(tx.Commit())
	return int(aff), nil
}

func reviewApprove(db *sql.DB, id int64) int {
	tx, err := db.Begin()
	must(err)
	res, err := tx.Exec(`UPDATE author_content SET status=2, visibility='public'
		WHERE id=? AND status=4`, id)
	must(err)
	aff, _ := res.RowsAffected()
	if aff == 0 {
		_ = tx.Rollback()
		return 0
	}
	_, err = tx.Exec(`INSERT INTO publish_event(content_id,action) VALUES(?, 'publish_reapprove')`, id)
	must(err)
	must(tx.Commit())
	return int(aff)
}

func softDelete(db *sql.DB, id int64) int {
	tx, err := db.Begin()
	must(err)
	res, err := tx.Exec(`UPDATE author_content SET status=3, visibility='private'
		WHERE id=? AND status IN (1,2,4)`, id)
	must(err)
	aff, _ := res.RowsAffected()
	if aff == 0 {
		_ = tx.Rollback()
		return 0
	}
	_, err = tx.Exec(`INSERT INTO publish_event(content_id,action) VALUES(?, 'delete')`, id)
	must(err)
	must(tx.Commit())
	return int(aff)
}

func visible(db *sql.DB, id int64, viewer string) bool {
	var status int
	var visibility string
	must(db.QueryRow(`SELECT status, visibility FROM author_content WHERE id=?`, id).Scan(&status, &visibility))
	if status == 3 {
		return false
	}
	if viewer == "author" {
		return true
	}
	return status == 2 && visibility == "public"
}

func tryRemoveAILabel(db *sql.DB, id int64) error {
	var ai int
	must(db.QueryRow(`SELECT ai_generated FROM author_content WHERE id=?`, id).Scan(&ai))
	if ai == 1 {
		return ErrAIImmutable
	}
	_, err := db.Exec(`UPDATE author_content SET ai_label='' WHERE id=?`, id)
	return err
}

func main() {
	addr := os.Getenv("MYSQL_ADDR")
	if addr == "" {
		addr = "127.0.0.1:13397"
	}
	db, err := sql.Open("mysql", fmt.Sprintf("root:root@tcp(%s)/ch70_1?parseTime=true&multiStatements=true", addr))
	must(err)
	defer db.Close()
	must(db.Ping())
	schema(db)
	fmt.Println("== 0. 环境 ==")
	var ver string
	must(db.QueryRow("SELECT VERSION()").Scan(&ver))
	fmt.Printf("MySQL=%s db=ch70_1 表=author_content/content_version/publish_event\n", ver)

	fmt.Println("\n== 1. 草稿、AI 标识与 10 并发乐观锁编辑 ==")
	id1 := createDraft(db, 401, "我的旅行计划", "第一天洛阳", 0, nil, true)
	var st1 int
	var vis1 string
	var v1, ai1 int
	var label1 string
	must(db.QueryRow(`SELECT status,visibility,version,ai_generated,ai_label FROM author_content WHERE id=?`, id1).
		Scan(&st1, &vis1, &v1, &ai1, &label1))
	statusName := map[int]string{0: "draft", 1: "scheduled", 2: "published", 3: "deleted", 4: "editing_review"}
	fmt.Printf("创建草稿 id=%d status=%s visibility=%s v%d AI=%d label=%q\n", id1, statusName[st1], vis1, v1, ai1, label1)
	var wg sync.WaitGroup
	ok, conflict := 0, 0
	var mu sync.Mutex
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := editContent(db, id1, 1, fmt.Sprintf("并发修改-%d", i), "正文")
			mu.Lock()
			if err == nil {
				ok++
			} else {
				conflict++
			}
			mu.Unlock()
		}(i)
	}
	wg.Wait()
	var curV, verRows int
	must(db.QueryRow(`SELECT version FROM author_content WHERE id=?`, id1).Scan(&curV))
	must(db.QueryRow(`SELECT COUNT(*) FROM content_version WHERE content_id=?`, id1).Scan(&verRows))
	fmt.Printf("10 并发编辑 expectedVersion=1：成功=%d 冲突=%d 当前版本=v%d 历史版本行数=%d\n", ok, conflict, curV, verRows)
	err = tryRemoveAILabel(db, id1)
	must(db.QueryRow(`SELECT ai_label FROM author_content WHERE id=?`, id1).Scan(&label1))
	fmt.Printf("尝试清除 AI 标识：错误=%v label 仍为 %q（AI 标识不可修改）\n", err, label1)

	fmt.Println("\n== 2. 已发布内容编辑 -> 修改待审/私密 -> 复核通过恢复公开 ==")
	off := -1
	id2 := createDraft(db, 402, "已发布文章", "旧正文", 1, &off, false)
	n, _ := publishDue(db, id2)
	fmt.Printf("先定时发布 id=%d affected=%d\n", id2, n)
	var vs2 string
	nv, err := editContent(db, id2, 1, "已发布文章（修改）", "新正文")
	must(err)
	var st2 int
	must(db.QueryRow(`SELECT status, visibility FROM author_content WHERE id=?`, id2).Scan(&st2, &vs2))
	fmt.Printf("已发布内容编辑后：v%d status=%d(%s) visibility=%s 公开可见=%v 作者可见=%v\n",
		nv, st2, statusName[st2], vs2, visible(db, id2, "public"), visible(db, id2, "author"))
	ra := reviewApprove(db, id2)
	must(db.QueryRow(`SELECT status, visibility FROM author_content WHERE id=?`, id2).Scan(&st2, &vs2))
	fmt.Printf("复核通过：affected=%d status=%d(%s) visibility=%s 公开可见=%v\n",
		ra, st2, statusName[st2], vs2, visible(db, id2, "public"))

	fmt.Println("\n== 3. 定时发布：未到期 0 条，到期 10 并发扫描只有 1 条生效 ==")
	off2 := 1
	id3 := createDraft(db, 403, "定时发布文章", "预约内容", 1, &off2, false)
	b, _ := publishDue(db, id3)
	fmt.Printf("未到期扫描：affected=%d\n", b)
	time.Sleep(1200 * time.Millisecond)
	due, ev := 0, 0
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, err := publishDue(db, id3)
			if err == nil && c == 1 {
				mu.Lock()
				due++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	var st3 int
	must(db.QueryRow(`SELECT status FROM author_content WHERE id=?`, id3).Scan(&st3))
	must(db.QueryRow(`SELECT COUNT(*) FROM publish_event WHERE content_id=? AND action='publish_scheduled'`, id3).Scan(&ev))
	fmt.Printf("到期 10 并发扫描：成功=%d status=%d(%s) publish_event(publish_scheduled)=%d\n", due, st3, statusName[st3], ev)

	fmt.Println("\n== 4. 删除幂等与软删除可见性 ==")
	d1 := softDelete(db, id3)
	d2 := softDelete(db, id3)
	var st3b int
	must(db.QueryRow(`SELECT status FROM author_content WHERE id=?`, id3).Scan(&st3b))
	fmt.Printf("删除：第一次 affected=%d 第二次 affected=%d status=%d(%s) 公开可见=%v\n",
		d1, d2, st3b, statusName[st3b], visible(db, id3, "public"))

	fmt.Println("\n== 5. 版本与发布事件汇总 ==")
	rows, _ := db.Query(`SELECT content_id, version, title FROM content_version ORDER BY content_id, version`)
	for rows.Next() {
		var cid int64
		var v int
		var t string
		must(rows.Scan(&cid, &v, &t))
		fmt.Printf("version content=%d v%d title=%q\n", cid, v, t)
	}
	rows.Close()
	erows, _ := db.Query(`SELECT content_id, action FROM publish_event ORDER BY id`)
	for erows.Next() {
		var cid int64
		var a string
		must(erows.Scan(&cid, &a))
		fmt.Printf("event content=%d action=%s\n", cid, a)
	}
	erows.Close()
	var total, aiTotal int
	must(db.QueryRow(`SELECT COUNT(*) FROM author_content`).Scan(&total))
	must(db.QueryRow(`SELECT COUNT(*) FROM author_content WHERE ai_label<>''`).Scan(&aiTotal))
	fmt.Printf("最终：author_content=%d 条，带 AI 标识=%d 条\n", total, aiTotal)
}
