// 70.3 生产版：MySQL 8.4.3（唯一键幂等 + 软删）+ Redis 8.10.2 ZSET 收件箱 + Go 扩散 worker。
// 覆盖：关注幂等、1062 冲突、软删复活、seq 快照分页、令牌桶限速、WRONGTYPE 停机保留游标、修复后续跑、
// 新增粉丝超快照排除、取关不回删收件箱、ZREMRANGEBYRANK 裁剪、mode=pull 降级开关。
//
// 运行：LUBAN703_MYSQL_DSN=root:pwd@tcp(mysql:3306)/ LUBAN703_REDIS_ADDR=redis:6379 go run ./production
package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/redis/go-redis/v9"
)

const (
	authorID     = int64(9001)
	feedMember   = "feed:000000009001"
	pageSize     = 100
	ratePerSec   = 500.0
	totalFanRows = 2501
	badInboxKey  = "inbox:2103"
)

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func main() {
	mode := flag.String("mode", "push", "push：跑扩散；pull：跳过 push，改由读路径合并发件箱")
	flag.Parse()
	if *mode == "pull" {
		fmt.Println("mode=pull：跳过 push 扩散，发布只写发件箱；读路径合并发件箱（写压力归零）")
		return
	}

	ctx := context.Background()
	dsn := envOr("LUBAN703_MYSQL_DSN", "root:@tcp(127.0.0.1:13390)/")
	rdbAddr := envOr("LUBAN703_REDIS_ADDR", "127.0.0.1:16393")

	admin, err := sql.Open("mysql", dsn)
	must(err)
	defer admin.Close()
	var mysqlVer string
	must(admin.QueryRowContext(ctx, "SELECT VERSION()").Scan(&mysqlVer))
	must2(admin.ExecContext(ctx, "DROP DATABASE IF EXISTS ch70_3_prod"))
	must2(admin.ExecContext(ctx, "CREATE DATABASE ch70_3_prod DEFAULT CHARACTER SET utf8mb4"))
	must2(admin.ExecContext(ctx, "USE ch70_3_prod"))

	db, err := sql.Open("mysql", dsn+"ch70_3_prod")
	must(err)
	defer db.Close()
	db.SetMaxOpenConns(8)

	rdb := redis.NewClient(&redis.Options{Addr: rdbAddr})
	defer rdb.Close()
	info, err := rdb.Info(ctx, "server").Result()
	must(err)

	fmt.Printf("# env: %s/%s, Go %s, MySQL %s, Redis %s, date=%s\n",
		runtime.GOOS, runtime.GOARCH, runtime.Version(), mysqlVer, grep(info, "redis_version:"), time.Now().Format("2006-01-02 15:04:05"))

	// ---------- 1. schema ----------
	must2(db.ExecContext(ctx, `CREATE TABLE follow (
  id BIGINT AUTO_INCREMENT PRIMARY KEY,
  follower_id BIGINT NOT NULL,
  followee_id BIGINT NOT NULL,
  state TINYINT NOT NULL DEFAULT 0,      -- 0 关注 1 取关软删 2 拉黑
  created_at BIGINT NOT NULL,
  seq BIGINT NOT NULL,                   -- 全局创建序，扩散快照与分页游标
  deleted_at DATETIME NULL DEFAULT NULL,
  UNIQUE KEY uk_follower_followee (follower_id, followee_id),
  KEY idx_followee_seq (followee_id, seq)
) ENGINE=InnoDB`))
	fmt.Println("== 1. 关注幂等：1062 / INSERT IGNORE / 软删 / 复活")
	ins := `INSERT INTO follow (follower_id, followee_id, state, created_at, seq) VALUES (1001, 2002, 0, 1760000000000, 1)`
	res, err := db.ExecContext(ctx, ins)
	must(err)
	n, _ := res.RowsAffected()
	fmt.Printf("首次 INSERT: RowsAffected=%d\n", n)
	_, err = db.ExecContext(ctx, ins)
	fmt.Printf("重复 INSERT 报错: %v\n", err)
	res, err = db.ExecContext(ctx, `INSERT IGNORE INTO follow (follower_id, followee_id, state, created_at, seq) VALUES (1001, 2002, 0, 1760000000000, 1)`)
	must(err)
	n, _ = res.RowsAffected()
	var cnt int
	must(db.QueryRowContext(ctx, `SELECT COUNT(*) FROM follow WHERE follower_id=1001 AND followee_id=2002`).Scan(&cnt))
	fmt.Printf("INSERT IGNORE: RowsAffected=%d 表内行数=%d\n", n, cnt)
	must2(db.ExecContext(ctx, `UPDATE follow SET state=1, deleted_at=NOW() WHERE follower_id=1001 AND followee_id=2002`))
	var active int
	must(db.QueryRowContext(ctx, `SELECT COUNT(*) FROM follow WHERE follower_id=1001 AND followee_id=2002 AND state=0 AND deleted_at IS NULL`).Scan(&active))
	fmt.Printf("软删后：有效关系=%d\n", active)
	res, err = db.ExecContext(ctx, `INSERT INTO follow (follower_id, followee_id, state, created_at, seq) VALUES (1001, 2002, 0, 1760000000000, 1)
ON DUPLICATE KEY UPDATE state=0, deleted_at=NULL`)
	must(err)
	n, _ = res.RowsAffected()
	var deletedAt sql.NullTime
	must(db.QueryRowContext(ctx, `SELECT deleted_at FROM follow WHERE follower_id=1001 AND followee_id=2002`).Scan(&deletedAt))
	fmt.Printf("复活 ON DUPLICATE KEY UPDATE: RowsAffected=%d deleted_at 为 NULL=%v\n", n, !deletedAt.Valid)

	// ---------- 2. 造 2501 条关系 ----------
	must2(db.ExecContext(ctx, "TRUNCATE TABLE follow"))
	var sb strings.Builder
	args := make([]any, 0, totalFanRows*5)
	sb.WriteString("INSERT INTO follow (follower_id, followee_id, state, created_at, seq) VALUES ")
	for i := 1; i <= totalFanRows; i++ {
		if i > 1 {
			sb.WriteString(",")
		}
		sb.WriteString("(?,?,?,?,?)")
		args = append(args, int64(2000+i), authorID, 0, int64(1760000000000+i), int64(i))
	}
	_, err = db.ExecContext(ctx, sb.String(), args...)
	must(err)
	var snapshot int64
	must(db.QueryRowContext(ctx, `SELECT MAX(seq) FROM follow WHERE followee_id=? AND state=0`, authorID).Scan(&snapshot))
	must(rdb.FlushDB(ctx).Err())
	fmt.Printf("== 2. 准备：%d 个粉丝（follower 2001..4501），snapshot seq=%d，Redis 已清空\n", totalFanRows, snapshot)

	// ---------- 3. 故障 1：收件箱 key 类型写坏，WRONGTYPE 让 worker 停机并保留游标 ----------
	fmt.Println("== 3. 失败路径：inbox:2103 被写成字符串，ZADD 报 WRONGTYPE")
	must(rdb.Set(ctx, badInboxKey, "oops", 0).Err())
	lim := newLimiter(ratePerSec, pageSize)
	start := time.Now()
	st1 := runWorker(ctx, db, rdb, 0, snapshot, lim)
	fmt.Printf("停机：游标 seq=%d，已写=%d，积压=%d，耗时=%s，限速等待=%s\n",
		st1.cursor, st1.rows, totalFanRows-st1.rows, time.Since(start).Round(time.Millisecond), st1.waited.Round(time.Millisecond))

	// 扩散中途新增一个粉丝：seq=2502 超过快照 2501，重启后也不应被写入
	must2(db.ExecContext(ctx, `INSERT INTO follow (follower_id, followee_id, state, created_at, seq) VALUES (999999, ?, 0, 1760000003000, 2502)`, authorID))

	// ---------- 4. 修复后从游标续跑 ----------
	fmt.Println("== 4. 修复：DEL inbox:2103，从游标 seq=100 续跑")
	must(rdb.Del(ctx, badInboxKey).Err())
	resumeStart := time.Now()
	st2 := runWorker(ctx, db, rdb, st1.cursor, snapshot, lim)
	totalDur := time.Since(start)
	waitedTotal := st1.waited + st2.waited
	fmt.Printf("续跑完成：新增页=%d，新增写入=%d，耗时=%s，限速等待=%s，实测速率=%.0f 行/秒\n",
		st2.pages, st2.rows, time.Since(resumeStart).Round(time.Millisecond), st2.waited.Round(time.Millisecond),
		float64(st1.rows+st2.rows)/time.Since(start).Seconds())
	fmt.Printf("合计：写入=%d，总耗时=%s（其中限速等待=%s），快照 seq=%d 排除新增粉丝 seq=2502\n",
		st1.rows+st2.rows, totalDur.Round(time.Millisecond), waitedTotal.Round(time.Millisecond), snapshot)
	existsNew, _ := rdb.Exists(ctx, "inbox:999999").Result()
	dbsize, _ := rdb.DBSize(ctx).Result()
	fmt.Printf("验证：EXISTS inbox:999999=%d；DBSIZE=%d\n", existsNew, dbsize)

	// ---------- 5. 取关软删不回删收件箱 ----------
	fmt.Println("== 5. 取关：软删关系，收件箱行仍在（出流按 state=0 过滤）")
	must2(db.ExecContext(ctx, `UPDATE follow SET state=1, deleted_at=NOW() WHERE follower_id=2005 AND followee_id=?`, authorID))
	exists05, _ := rdb.Exists(ctx, "inbox:2005").Result()
	zcard05, _ := rdb.ZCard(ctx, "inbox:2005").Result()
	var active2005 int
	must(db.QueryRowContext(ctx, `SELECT COUNT(*) FROM follow WHERE follower_id=2005 AND followee_id=? AND state=0`, authorID).Scan(&active2005))
	fmt.Printf("inbox:2005 EXISTS=%d ZCARD=%d；有效关系=%d\n", exists05, zcard05, active2005)

	// ---------- 6. 收件箱裁剪 ----------
	fmt.Println("== 6. 裁剪：三个收件箱 1 / 120 / 120 条，ZREMRANGEBYRANK 后 1 / 100 / 100")
	for i := 0; i < 119; i++ {
		for _, id := range []int{2002, 2003} {
			key := fmt.Sprintf("inbox:%d", id)
			member := fmt.Sprintf("feed:%012d", 10000+i)
			must(rdb.ZAdd(ctx, key, redis.Z{Score: float64(1760000100000 + i), Member: member}).Err())
		}
	}
	before := map[int]int64{}
	for _, id := range []int{2001, 2002, 2003} {
		before[id], _ = rdb.ZCard(ctx, fmt.Sprintf("inbox:%d", id)).Result()
	}
	removed2, err := rdb.ZRemRangeByRank(ctx, "inbox:2002", 0, -101).Result()
	must(err)
	removed3, err := rdb.ZRemRangeByRank(ctx, "inbox:2003", 0, -101).Result()
	must(err)
	removed1, err := rdb.ZRemRangeByRank(ctx, "inbox:2001", 0, -101).Result()
	must(err)
	var c1, c2, c3 int64
	c1, _ = rdb.ZCard(ctx, "inbox:2001").Result()
	c2, _ = rdb.ZCard(ctx, "inbox:2002").Result()
	c3, _ = rdb.ZCard(ctx, "inbox:2003").Result()
	fmt.Printf("裁剪前 ZCARD：1=%d 120=%d 120=%d\n", before[2001], before[2002], before[2003])
	fmt.Printf("ZREMRANGEBYRANK inbox:2001 0 -101 返回=%d；inbox:2002 返回=%d；inbox:2003 返回=%d\n", removed1, removed2, removed3)
	fmt.Printf("裁剪后 ZCARD：inbox:2001=%d inbox:2002=%d inbox:2003=%d 合计=%d\n", c1, c2, c3, c1+c2+c3)
}

type workerStats struct {
	pages, rows, retries int
	cursor               int64
	waited               time.Duration
}

// runWorker 从 startCursor 开始按 seq keyset 分页，每页做令牌桶限速 + pipeline ZADD + 按页最多重试 3 次。
func runWorker(ctx context.Context, db *sql.DB, rdb *redis.Client, startCursor, snapshot int64, lim *limiter) workerStats {
	st := workerStats{cursor: startCursor}
	pageNo := 0
	for {
		pageNo++
		rows, err := db.QueryContext(ctx, `SELECT follower_id, seq FROM follow
WHERE followee_id=? AND state=0 AND seq>? AND seq<=? ORDER BY seq LIMIT ?`, authorID, st.cursor, snapshot, pageSize)
		must(err)
		type fan struct{ id, seq int64 }
		var page []fan
		for rows.Next() {
			var f fan
			must(rows.Scan(&f.id, &f.seq))
			page = append(page, f)
		}
		rows.Close()
		if len(page) == 0 {
			return st
		}
		st.waited += lim.wait(len(page))
		var lastErr error
		ok := false
		for attempt := 1; attempt <= 3; attempt++ {
			pipe := rdb.Pipeline()
			for _, f := range page {
				pipe.ZAdd(ctx, fmt.Sprintf("inbox:%d", f.id), redis.Z{Score: float64(1760000000000 + f.seq), Member: feedMember})
			}
			_, err := pipe.Exec(ctx)
			if err == nil {
				ok = true
				break
			}
			lastErr = err
			st.retries++
			fmt.Printf("页 %d 写失败（第 %d/3 次）: %v\n", pageNo, attempt, err)
		}
		if !ok {
			fmt.Printf("worker 停机：页 %d 重试 3 次仍失败（%v），保留游标 seq=%d，已写 %d 行\n", pageNo, lastErr, st.cursor, st.rows)
			return st
		}
		st.pages++
		st.rows += len(page)
		st.cursor = page[len(page)-1].seq
	}
}

type limiter struct {
	rate, cap, tokens float64
	last              time.Time
}

func newLimiter(rate float64, cap int) *limiter {
	return &limiter{rate: rate, cap: float64(cap), tokens: float64(cap), last: time.Now()}
}

func (l *limiter) wait(n int) time.Duration {
	start := time.Now()
	for l.tokens < float64(n) {
		need := (float64(n) - l.tokens) / l.rate
		time.Sleep(time.Duration(need * float64(time.Second)))
		now := time.Now()
		l.tokens += now.Sub(l.last).Seconds() * l.rate
		if l.tokens > l.cap {
			l.tokens = l.cap
		}
		l.last = now
	}
	l.tokens -= float64(n)
	return time.Since(start)
}

func grep(s, prefix string) string {
	for i := 0; i+len(prefix) <= len(s); i++ {
		if s[i:i+len(prefix)] == prefix {
			j := i + len(prefix)
			for j < len(s) && s[j] != '\n' && s[j] != '\r' {
				j++
			}
			return s[i+len(prefix) : j]
		}
	}
	return ""
}

func must(err error) {
	if err != nil {
		fmt.Println("FATAL:", err)
		os.Exit(1)
	}
}
func must2(_ sql.Result, err error) { must(err) }
