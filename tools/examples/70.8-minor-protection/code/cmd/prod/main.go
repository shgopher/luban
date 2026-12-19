// 生产版：MySQL 8.4.3 + Redis 8.10.2 跑通未成年人保护链路。
// 运行：MYSQL_ADDR=127.0.0.1:13397 REDIS_ADDR=127.0.0.1:16397 go run ./cmd/prod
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

var usageLua = redis.NewScript(`
local used = tonumber(redis.call('GET', KEYS[1]) or '0')
local cost = tonumber(ARGV[1])
local limit = tonumber(ARGV[2])
if used + cost > limit then
  return -1
end
local n = redis.call('INCRBY', KEYS[1], cost)
if n == cost then
  redis.call('EXPIRE', KEYS[1], ARGV[3])
end
return n
`)

func main() {
	dsn := "root:root@tcp(" + envOr("MYSQL_ADDR", "127.0.0.1:13397") + ")/ch70_9?parseTime=true&loc=Local&charset=utf8mb4"
	db, err := sql.Open("mysql", dsn)
	must(err)
	defer db.Close()
	must(db.Ping())
	rdb := redis.NewClient(&redis.Options{Addr: envOr("REDIS_ADDR", "127.0.0.1:16397")})
	defer rdb.Close()
	must(rdb.Ping(ctx).Err())
	setup(db)
	loc := time.FixedZone("CST", 8*3600)
	now := time.Now().In(loc)

	fmt.Println("== 1. 年龄分档与内容分级过滤 ==")
	type urow struct {
		id    int
		age   int
		youth bool
	}
	users := []urow{}
	rows, err := db.Query(`SELECT user_id, TIMESTAMPDIFF(YEAR, birth_date, CURDATE()), youth_mode FROM user_profile ORDER BY user_id`)
	must(err)
	for rows.Next() {
		var u urow
		var y int
		must(rows.Scan(&u.id, &u.age, &y))
		u.youth = y == 1
		users = append(users, u)
	}
	rows.Close()
	for _, u := range users {
		limit := maxRating(u.age, u.youth)
		var n int
		must(db.QueryRow(`SELECT COUNT(*) FROM content_item WHERE rating <= ?`, limit).Scan(&n))
		fmt.Printf("  user=%d age=%d youth=%v maxRating=%d 可见=%d 条\n", u.id, u.age, u.youth, limit, n)
	}
	var newRating int
	must(db.QueryRow(`SELECT rating FROM content_item WHERE id=99`).Scan(&newRating))
	var teenCount int
	must(db.QueryRow(`SELECT COUNT(*) FROM content_item WHERE rating <= 12`).Scan(&teenCount))
	fmt.Printf("  未填评级的新帖 id=99 默认 rating=%d，teen 可见仍为 %d 条\n", newRating, teenCount)

	fmt.Println("\n== 2. 时长额度：并发下先 GET 后 INCRBY 会超用 ==")
	limit := policyValue(db, "youth_daily_minutes")
	keyToday := usageKey(301, now)
	must(rdb.Del(ctx, keyToday).Err())
	var wg sync.WaitGroup
	var naiveOK int32
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if naiveUseMinute(rdb, keyToday, limit) {
				atomic.AddInt32(&naiveOK, 1)
			}
		}()
	}
	wg.Wait()
	used, _ := rdb.Get(ctx, keyToday).Int()
	fmt.Printf("  naive：20 个并发请求放行 %d 次，已用 %d 分钟（配置上限 %d）\n", naiveOK, used, limit)

	must(rdb.Del(ctx, keyToday).Err())
	var luaOK, luaNo int32
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, _ := luaUseMinute(rdb, keyToday, limit, secondsToMidnight(now))
			if ok {
				atomic.AddInt32(&luaOK, 1)
			} else {
				atomic.AddInt32(&luaNo, 1)
			}
		}()
	}
	wg.Wait()
	used, _ = rdb.Get(ctx, keyToday).Int()
	ttl, _ := rdb.TTL(ctx, keyToday).Result()
	fmt.Printf("  Lua 原子：20 个并发请求放行 %d 次，拒绝 %d 次，已用 %d/%d 分钟，TTL=%d 秒\n",
		luaOK, luaNo, used, limit, int(ttl.Seconds()))
	o, msg := luaUseMinute(rdb, keyToday, limit, secondsToMidnight(now))
	fmt.Printf("  再请求 1 分钟：allowed=%v msg=%s\n", o, msg)

	tomorrowKey := usageKey(301, now.AddDate(0, 0, 1))
	tomorrowUsed, _ := rdb.Get(ctx, tomorrowKey).Int()
	fmt.Printf("  跨天：明日 key=%s 已用=%d 分钟（日期进入 key，跨天自动换新 key）\n", tomorrowKey, tomorrowUsed)

	fmt.Println("\n== 3. 消费上限：并发先查后插会超买 ==")
	limit = policyValue(db, "youth_monthly_limit")
	_, err = db.Exec(`TRUNCATE TABLE spend_ledger`)
	must(err)
	var naiveBuyOK int32
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if naiveSpend(db, 301, 30, limit, fmt.Sprintf("naive:%d", i)) == nil {
				atomic.AddInt32(&naiveBuyOK, 1)
			}
		}(i)
	}
	wg.Wait()
	var naiveSum int
	must(db.QueryRow(`SELECT COALESCE(SUM(amount),0) FROM spend_ledger WHERE user_id=301`).Scan(&naiveSum))
	fmt.Printf("  naive：10 个并发各消费 30 元，成功 %d 次，已用 %d 元（上限 %d）\n", naiveBuyOK, naiveSum, limit)

	_, err = db.Exec(`TRUNCATE TABLE spend_ledger`)
	must(err)
	var safeOK, safeNo int32
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			ok, err := safeSpend(db, 301, 30, limit, fmt.Sprintf("buy:%d", i))
			if err != nil {
				panic(err)
			}
			if ok {
				atomic.AddInt32(&safeOK, 1)
			} else {
				atomic.AddInt32(&safeNo, 1)
			}
		}(i)
	}
	wg.Wait()
	var safeSum int
	must(db.QueryRow(`SELECT COALESCE(SUM(amount),0) FROM spend_ledger WHERE user_id=301`).Scan(&safeSum))
	fmt.Printf("  事务+FOR UPDATE：成功 %d 次，拒绝 %d 次，已用 %d 元，剩余 %d 元\n", safeOK, safeNo, safeSum, limit-safeSum)

	fmt.Println("\n== 4. 私信限制：客户端伪造参数与读取数据库校验 ==")
	fmt.Printf("  naive 信任请求里的 adult_claim=true：%s\n", sendDMNaive(301, true))
	fmt.Printf("  safe 读库里 youth_mode：child=%s，adult=%s\n", sendDMSafe(db, 301, 302), sendDMSafe(db, 303, 302))

	fmt.Println("\n== 5. 家长监护：绑定码一次性，并发只成功一次 ==")
	_, err = db.Exec(`INSERT INTO guardian_bind(guardian_id, child_id, code, status, expires_at)
		VALUES (901, 301, 'G-8F2K', 0, DATE_ADD(NOW(), INTERVAL 10 MINUTE))`)
	must(err)
	var bindOK int32
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if bindGuardian(db, "G-8F2K", 901, 301) {
				atomic.AddInt32(&bindOK, 1)
			}
		}()
	}
	wg.Wait()
	replay := bindGuardian(db, "G-8F2K", 901, 301)
	var bound int
	must(db.QueryRow(`SELECT COUNT(*) FROM user_profile WHERE user_id=301 AND guardian_id=901`).Scan(&bound))
	usedAfter, _ := rdb.Get(ctx, keyToday).Int()
	var ym int
	must(db.QueryRow(`SELECT youth_mode FROM user_profile WHERE user_id=301`).Scan(&ym))
	fmt.Printf("  5 个并发绑定成功 %d 次，重复使用同一码=%v，user.guardian 绑定=%d 条\n", bindOK, replay, bound)
	fmt.Printf("  家长端可查：youth_mode=%d 今日已用=%d/%d 分钟\n", ym, usedAfter, policyValue(db, "youth_daily_minutes"))

	fmt.Println("\n== 6. 可退：限时配置改小再回滚到上一版 ==")
	updatePolicy(db, "youth_daily_minutes", 2)
	fmt.Printf("  改小后：youth_daily_minutes=%d（version=%d）\n", policyValue(db, "youth_daily_minutes"), policyVersion(db, "youth_daily_minutes"))
	must(rdb.Del(ctx, keyToday).Err())
	var smallOK int32
	for i := 0; i < 3; i++ {
		if ok, _ := luaUseMinute(rdb, keyToday, policyValue(db, "youth_daily_minutes"), secondsToMidnight(now)); ok {
			smallOK++
		}
	}
	fmt.Printf("  限额 2 分钟时连发 3 次：放行 %d 次\n", smallOK)
	rollbackPolicy(db, "youth_daily_minutes")
	fmt.Printf("  回滚后：youth_daily_minutes=%d（version=%d）\n", policyValue(db, "youth_daily_minutes"), policyVersion(db, "youth_daily_minutes"))
	must(rdb.Del(ctx, keyToday).Err())
	var backOK int32
	for i := 0; i < 5; i++ {
		if ok, _ := luaUseMinute(rdb, keyToday, policyValue(db, "youth_daily_minutes"), secondsToMidnight(now)); ok {
			backOK++
		}
	}
	fmt.Printf("  恢复 5 分钟后连发 5 次：放行 %d 次\n", backOK)
}

func maxRating(age int, youth bool) int {
	if age < 14 {
		return 7
	}
	if age < 18 || youth {
		return 12
	}
	return 18
}

func setup(db *sql.DB) {
	ddl := []string{
		`DROP TABLE IF EXISTS guardian_bind, spend_ledger, content_item, policy_history, policy_config, user_profile`,
		`CREATE TABLE user_profile (
			user_id BIGINT PRIMARY KEY, birth_date DATE NOT NULL,
			youth_mode TINYINT NOT NULL DEFAULT 0, guardian_id BIGINT NULL
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE content_item (
			id BIGINT PRIMARY KEY, title VARCHAR(64) NOT NULL,
			rating TINYINT NOT NULL DEFAULT 18
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE spend_ledger (
			id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY, user_id BIGINT NOT NULL,
			amount INT NOT NULL, biz_key VARCHAR(64) NOT NULL, created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE KEY uk_biz_key (biz_key)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE guardian_bind (
			id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY, guardian_id BIGINT NOT NULL, child_id BIGINT NOT NULL,
			code VARCHAR(16) NOT NULL, status TINYINT NOT NULL DEFAULT 0, expires_at DATETIME NOT NULL,
			UNIQUE KEY uk_code (code)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE policy_config (
			name VARCHAR(64) PRIMARY KEY, value INT NOT NULL, version INT NOT NULL DEFAULT 1
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE policy_history (
			id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY, name VARCHAR(64) NOT NULL,
			old_value INT NOT NULL, new_value INT NOT NULL, created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`INSERT INTO user_profile(user_id, birth_date, youth_mode) VALUES
			(301,'2015-06-01',1),(302,'2010-01-01',1),(303,'2000-01-01',0)`,
		`INSERT INTO content_item(id,title,rating) VALUES
			(1,'儿童手工',0),(2,'科普动画',7),(3,'历史故事',12),(4,'悬疑推理',16),(5,'成人向讨论',18)`,
		`INSERT INTO content_item(id,title) VALUES (99,'未分级新帖')`,
		`INSERT INTO policy_config(name,value) VALUES ('youth_daily_minutes',5),('youth_monthly_limit',80)`,
	}
	for _, s := range ddl {
		_, err := db.Exec(s)
		must(err)
	}
}

func usageKey(uid int, t time.Time) string {
	return fmt.Sprintf("youth:usage:%d:%s", uid, t.Format("20060102"))
}

func secondsToMidnight(now time.Time) int {
	next := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location())
	sec := int(next.Sub(now).Seconds())
	if sec < 1 {
		sec = 1
	}
	return sec
}

func naiveUseMinute(rdb *redis.Client, key string, limit int) bool {
	used, _ := rdb.Get(ctx, key).Int()
	if used+1 > limit {
		return false
	}
	time.Sleep(100 * time.Millisecond)
	rdb.IncrBy(ctx, key, 1)
	return true
}

func luaUseMinute(rdb *redis.Client, key string, limit, ttlSec int) (bool, string) {
	res, err := usageLua.Run(ctx, rdb, []string{key}, 1, limit, ttlSec).Int()
	must(err)
	if res < 0 {
		return false, fmt.Sprintf("今日可用时长不足（%d 分钟上限已到）", limit)
	}
	return true, "ok"
}

func naiveSpend(db *sql.DB, uid, amount, limit int, biz string) error {
	var used int
	_ = db.QueryRow(`SELECT COALESCE(SUM(amount),0) FROM spend_ledger
		WHERE user_id=? AND created_at >= DATE_FORMAT(NOW(), '%Y-%m-01')`, uid).Scan(&used)
	if used+amount > limit {
		return fmt.Errorf("over limit")
	}
	time.Sleep(100 * time.Millisecond)
	_, err := db.Exec(`INSERT INTO spend_ledger(user_id, amount, biz_key) VALUES (?,?,?)`, uid, amount, biz)
	return err
}

func safeSpend(db *sql.DB, uid, amount, limit int, biz string) (bool, error) {
	tx, err := db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var lockID int
	if err := tx.QueryRow(`SELECT user_id FROM user_profile WHERE user_id=? FOR UPDATE`, uid).Scan(&lockID); err != nil {
		return false, err
	}
	var used int
	if err := tx.QueryRow(`SELECT COALESCE(SUM(amount),0) FROM spend_ledger
		WHERE user_id=? AND created_at >= DATE_FORMAT(NOW(), '%Y-%m-01')`, uid).Scan(&used); err != nil {
		return false, err
	}
	if used+amount > limit {
		return false, tx.Commit()
	}
	if _, err := tx.Exec(`INSERT INTO spend_ledger(user_id, amount, biz_key) VALUES (?,?,?)`, uid, amount, biz); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

// sendDMNaive 信任客户端传上来的 adult_claim。
func sendDMNaive(uid int, adultClaim bool) string {
	if !adultClaim {
		return "拒绝 403（未成年，禁止私信陌生人）"
	}
	return "允许发送私信"
}

// sendDMSafe 只信数据库里的年龄与 youth_mode，忽略客户端参数。
func sendDMSafe(db *sql.DB, uid, target int) string {
	var age, ym int
	err := db.QueryRow(`SELECT TIMESTAMPDIFF(YEAR, birth_date, CURDATE()), youth_mode
		FROM user_profile WHERE user_id=?`, uid).Scan(&age, &ym)
	if err != nil {
		return "拒绝 403（未知用户，fail-closed）"
	}
	if age < 18 || ym == 1 {
		return "拒绝 403（未成年或青少年模式，禁止私信陌生人）"
	}
	return "允许发送私信"
}

func bindGuardian(db *sql.DB, code string, guardian, child int) bool {
	res, err := db.Exec(`UPDATE guardian_bind SET status=1
		WHERE code=? AND status=0 AND expires_at > NOW()`, code)
	must(err)
	n, _ := res.RowsAffected()
	if n != 1 {
		return false
	}
	_, err = db.Exec(`UPDATE user_profile SET guardian_id=? WHERE user_id=?`, guardian, child)
	must(err)
	return true
}

func policyValue(db *sql.DB, name string) int {
	var v int
	must(db.QueryRow(`SELECT value FROM policy_config WHERE name=?`, name).Scan(&v))
	return v
}

func policyVersion(db *sql.DB, name string) int {
	var v int
	must(db.QueryRow(`SELECT version FROM policy_config WHERE name=?`, name).Scan(&v))
	return v
}

func updatePolicy(db *sql.DB, name string, newVal int) {
	tx, err := db.Begin()
	must(err)
	defer tx.Rollback()
	var old int
	must(tx.QueryRow(`SELECT value FROM policy_config WHERE name=? FOR UPDATE`, name).Scan(&old))
	_, err = tx.Exec(`INSERT INTO policy_history(name, old_value, new_value) VALUES (?,?,?)`, name, old, newVal)
	must(err)
	_, err = tx.Exec(`UPDATE policy_config SET value=?, version=version+1 WHERE name=?`, newVal, name)
	must(err)
	must(tx.Commit())
}

func rollbackPolicy(db *sql.DB, name string) {
	tx, err := db.Begin()
	must(err)
	defer tx.Rollback()
	var oldVal int
	must(tx.QueryRow(`SELECT old_value FROM policy_history WHERE name=? ORDER BY id DESC LIMIT 1`, name).Scan(&oldVal))
	_, err = tx.Exec(`UPDATE policy_config SET value=?, version=version+1 WHERE name=?`, oldVal, name)
	must(err)
	must(tx.Commit())
}