// 生产版 A：MySQL 8.4.3 ngram 全文索引 + 标签归一 + 审核态过滤 + 可退。
// 运行：MYSQL_ADDR=127.0.0.1:13397 REDIS_ADDR=127.0.0.1:16397 go run ./cmd/ngram
package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"

	_ "github.com/go-sql-driver/mysql"
	"github.com/redis/go-redis/v9"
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
	mysqlAddr := envOr("MYSQL_ADDR", "127.0.0.1:13397")
	redisAddr := envOr("REDIS_ADDR", "127.0.0.1:16397")
	db, err := sql.Open("mysql", "root:root@tcp("+mysqlAddr+")/ch70_7?parseTime=true&charset=utf8mb4&timeout=5s")
	must(err)
	defer db.Close()
	must(db.Ping())
	rdb := redis.NewClient(&redis.Options{Addr: redisAddr})
	must(rdb.Ping(ctx).Err())

	setup(db)

	fmt.Println("== 1. 话题标签：归一前（同一话题被拆成两个）==")
	rows := query(db, `SELECT ct.raw_tag, COUNT(*) FROM content_tag ct
		JOIN content c ON c.id = ct.content_id AND c.state = 1
		GROUP BY ct.raw_tag ORDER BY COUNT(*) DESC, ct.raw_tag`)
	for _, r := range rows {
		fmt.Printf("  %-14s %s\n", r[0], r[1])
	}
	fmt.Println("== 2. 话题标签：按别名表归一后（只算 state=1）==")
	rows = query(db, `SELECT COALESCE(a.canonical, ct.raw_tag) AS topic, COUNT(*)
		FROM content_tag ct
		JOIN content c ON c.id = ct.content_id AND c.state = 1
		LEFT JOIN tag_alias a ON a.alias = ct.raw_tag
		GROUP BY topic ORDER BY COUNT(*) DESC, topic`)
	for _, r := range rows {
		fmt.Printf("  %-14s %s\n", r[0], r[1])
	}

	fmt.Println("\n== 3. 搜索「避坑 定金」（ngram FULLTEXT + 关联 content 过滤 state=1）==")
	rows = query(db, `SELECT s.content_id, c.title, ROUND(MATCH(s.title, s.body) AGAINST ('避坑 定金' IN BOOLEAN MODE), 4)
		FROM content_search s JOIN content c ON c.id = s.content_id AND c.state = 1
		WHERE MATCH(s.title, s.body) AGAINST ('避坑 定金' IN BOOLEAN MODE)
		ORDER BY MATCH(s.title, s.body) AGAINST ('避坑 定金' IN BOOLEAN MODE) DESC, s.content_id DESC LIMIT 20`)
	for _, r := range rows {
		fmt.Printf("  doc=%s score=%s %s\n", r[0], r[2], r[1])
	}

	fmt.Println("\n== 4. 失败路径 1：查询忘写 state 过滤（索引里的待审/下架内容全部泄露）==")
	rows = query(db, `SELECT s.content_id, s.state, s.title
		FROM content_search s
		WHERE MATCH(s.title, s.body) AGAINST ('避坑 定金' IN BOOLEAN MODE)
		ORDER BY s.content_id`)
	for _, r := range rows {
		fmt.Printf("  doc=%s state=%s %s\n", r[0], r[1], r[2])
	}
	fmt.Println("  修正：JOIN content c ON c.id=s.content_id AND c.state=1 后只剩 state=1 的 2 条")

	fmt.Println("\n== 5. 失败路径 2：内容下架只改主表、没同步索引 ==")
	_, err = db.Exec(`UPDATE content SET state = 3 WHERE id = 2`)
	must(err)
	cnt := scalar(db, `SELECT COUNT(*) FROM content_search s
		WHERE s.state = 1 AND MATCH(s.title, s.body) AGAINST ('避坑 定金' IN BOOLEAN MODE)`)
	fmt.Printf("  主表 state 已改 3，但索引 s.state 仍为 1 → 搜索仍返回 %s 条（含已下架 doc=2）\n", cnt)
	_, err = db.Exec(`UPDATE content_search s JOIN content c ON c.id = s.content_id SET s.state = c.state WHERE c.id = 2`)
	must(err)
	rows = query(db, `SELECT s.content_id, c.title FROM content_search s
		JOIN content c ON c.id = s.content_id AND c.state = 1
		WHERE MATCH(s.title, s.body) AGAINST ('避坑 定金' IN BOOLEAN MODE)
		ORDER BY s.content_id DESC`)
	fmt.Print("  修复并把索引 state 同步为 3 后：")
	for _, r := range rows {
		fmt.Printf("doc=%s ", r[0])
	}
	fmt.Println("（共", len(rows), "条，doc=2 已不可见）")

	fmt.Println("\n== 6. 失败路径 3：单字查询「避」在 ngram_token_size=2 下返回 0 条 ==")
	n := scalar(db, `SELECT COUNT(*) FROM content_search s
		WHERE s.state = 1 AND MATCH(s.title, s.body) AGAINST ('避' IN BOOLEAN MODE)`)
	fmt.Printf("  AGAINST('避') 命中 = %s 条\n", n)
	q := "避"
	if runes := []rune(strings.TrimSpace(q)); len(runes) < 2 {
		fmt.Printf("  护栏：查询「%s」只有 %d 个字，接口返回 400「搜索词至少 2 个字」（不把空结果误判成没内容）\n", q, len(runes))
	}

	fmt.Println("\n== 7. 可退：关闭搜索入口，回退到话题页 ==")
	must(rdb.Set(ctx, "search:enabled", "0", 0).Err())
	rows = query(db, `SELECT ct.content_id, c.title FROM content_tag ct
		JOIN content c ON c.id = ct.content_id AND c.state = 1
		LEFT JOIN tag_alias a ON a.alias = ct.raw_tag
		WHERE COALESCE(a.canonical, ct.raw_tag) = '双11避坑' ORDER BY ct.content_id DESC`)
	enabled, _ := rdb.Get(ctx, "search:enabled").Result()
	fmt.Printf("  search:enabled=%s → 搜索关闭，话题页「双11避坑」兜底返回：\n", enabled)
	for _, r := range rows {
		fmt.Printf("    doc=%s %s\n", r[0], r[1])
	}
	_ = rdb.Set(ctx, "search:enabled", "1", 0).Err()
}

func setup(db *sql.DB) {
	stmts := []string{
		`DROP TABLE IF EXISTS content_tag`,
		`DROP TABLE IF EXISTS tag_alias`,
		`DROP TABLE IF EXISTS content_search`,
		`DROP TABLE IF EXISTS content`,
		`CREATE TABLE content (
			id BIGINT PRIMARY KEY,
			title VARCHAR(200) NOT NULL,
			body TEXT NOT NULL,
			state TINYINT NOT NULL DEFAULT 2 COMMENT '1 已通过 2 待审 3 下架'
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE content_search (
			content_id BIGINT PRIMARY KEY,
			title VARCHAR(200) NOT NULL,
			body TEXT NOT NULL,
			state TINYINT NOT NULL,
			FULLTEXT KEY ft_title_body (title, body) WITH PARSER ngram
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE tag_alias (
			alias VARCHAR(64) PRIMARY KEY,
			canonical VARCHAR(64) NOT NULL
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE content_tag (
			content_id BIGINT NOT NULL,
			raw_tag VARCHAR(64) NOT NULL,
			PRIMARY KEY (content_id, raw_tag)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	}
	for _, s := range stmts {
		_, err := db.Exec(s)
		must(err)
	}
	docs := []struct {
		id                int
		title, body       string
		state             int
		tags              []string
	}{
		{1, "双11避坑指南：先看这三条", "先查历史价格，再看定金规则，最后看运费险", 1, []string{"双十一避坑", "购物"}},
		{2, "双11避坑：定金和订金的区别", "定金不退，订金可退，付款前看清", 1, []string{"双11避坑", "定金"}},
		{3, "双11避坑黑名单", "这份名单里都是刷单店铺", 2, []string{"双十一避坑"}},
		{4, "双11避坑旧帖", "去年的避坑经验，已经部分失效", 3, []string{"双11避坑"}},
		{5, "双11购物车清单", "洗衣液、纸巾和猫粮", 1, []string{"购物"}},
	}
	for _, d := range docs {
		_, err := db.Exec(`INSERT INTO content(id,title,body,state) VALUES (?,?,?,?)`, d.id, d.title, d.body, d.state)
		must(err)
		_, err = db.Exec(`INSERT INTO content_search(content_id,title,body,state) VALUES (?,?,?,?)`, d.id, d.title, d.body, d.state)
		must(err)
		for _, t := range d.tags {
			_, err = db.Exec(`INSERT INTO content_tag(content_id,raw_tag) VALUES (?,?)`, d.id, t)
			must(err)
		}
	}
	_, err := db.Exec(`INSERT INTO tag_alias(alias,canonical) VALUES ('双十一避坑','双11避坑')`)
	must(err)
}

func query(db *sql.DB, q string) [][]string {
	rows, err := db.Query(q)
	must(err)
	defer rows.Close()
	cols, _ := rows.Columns()
	var out [][]string
	for rows.Next() {
		vals := make([]sql.NullString, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		must(rows.Scan(ptrs...))
		row := make([]string, len(cols))
		for i, v := range vals {
			if v.Valid {
				row[i] = v.String
			} else {
				row[i] = "NULL"
			}
		}
		out = append(out, row)
	}
	return out
}

func scalar(db *sql.DB, q string) string {
	var s sql.NullString
	must(db.QueryRow(q).Scan(&s))
	if !s.Valid {
		return "0"
	}
	return s.String
}