// 43.7 生产版二：落盘 + 扫描 + 可取消（MySQL 8.0）
//
// 这条路线回答三个 RocketMQ 定时消息答不了的问题：
//  1) 消息到期前能不能取消（RocketMQ 5.x 的定时消息不能撤）
//  2) 定时消息量到千万级、要求“到点必达且有记录”时，记录在哪
//  3) 扫描凭什么不打爆数据库（分批 + SKIP LOCKED + 索引）
//
// 模式：
//
//	-mode seed    建表 + 灌 300 条任务（其中 20 条立刻取消）
//	-mode worker  扫描到期任务：领取 → 执行 → 标记完成；-for 控制跑多久，-crash-after 模拟崩溃
//	-mode cancel  演示“到期前取消”，并把已过期的任务拒掉
//	-mode verify  汇总：状态分布、投递次数、重复次数、延迟分布
//
// 跑之前：MySQL 8.0 在 127.0.0.1:13318，库 demo
package main

import (
	"database/sql"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"sort"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

const dsn = "root:demo@tcp(127.0.0.1:13318)/demo?parseTime=true&loc=Local&multiStatements=true"

func open() *sql.DB {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		panic(err)
	}
	db.SetMaxOpenConns(10)
	if err := db.Ping(); err != nil {
		panic(err)
	}
	return db
}

func main() {
	mode := flag.String("mode", "worker", "seed | worker | cancel | verify")
	batch := flag.Int("batch", 50, "每次领取多少条")
	interval := flag.Duration("interval", 200*time.Millisecond, "扫描间隔")
	runFor := flag.Duration("for", 10*time.Second, "worker 跑多久")
	crashAfter := flag.Duration("crash-after", 0, "领到任务后多久模拟进程崩溃（kill -9）")
	crashGap := flag.Bool("crash-gap", false, "崩溃点选在“副作用已写、状态还没改”的缝隙里（这里才有重复投递）")
	key := flag.String("key", "", "cancel 模式：要取消的 biz_key")
	flag.Parse()

	db := open()
	defer db.Close()

	switch *mode {
	case "seed":
		seed(db)
	case "worker":
		worker(db, *batch, *interval, *runFor, *crashAfter, *crashGap)
	case "cancel":
		cancel(db, *key)
	case "verify":
		verify(db)
	default:
		fmt.Println("未知 mode")
		os.Exit(1)
	}
}

// seed：建表 + 灌数据。due_at 上必须有索引，否则扫描就是全表扫
func seed(db *sql.DB) {
	schema := `
DROP TABLE IF EXISTS delivered;
DROP TABLE IF EXISTS delay_task;
CREATE TABLE delay_task (
  id          BIGINT AUTO_INCREMENT PRIMARY KEY,
  biz_key     VARCHAR(64)  NOT NULL,
  due_at      DATETIME(3)  NOT NULL,
  status      VARCHAR(16)  NOT NULL DEFAULT 'pending',  -- pending / running / done / canceled
  lease_until DATETIME(3)  NULL,                        -- 领取后的租约，过期可被重新领取
  payload     VARCHAR(128) NOT NULL,
  fired_at    DATETIME(3)  NULL,
  UNIQUE KEY uk_biz (biz_key),
  KEY idx_due (status, due_at),                         -- 扫描走这条索引
  KEY idx_lease (status, lease_until)
) ENGINE=InnoDB;

CREATE TABLE delivered (
  biz_key    VARCHAR(64) NOT NULL PRIMARY KEY,          -- 幂等键：同一业务事件只生效一次
  payload    VARCHAR(128) NOT NULL,
  attempts   INT NOT NULL DEFAULT 1,                    -- 被投递了几次（>1 就是重复投递）
  first_at   DATETIME(3) NOT NULL
) ENGINE=InnoDB;
`
	if _, err := db.Exec(schema); err != nil {
		panic(err)
	}

	r := rand.New(rand.NewSource(42))
	var canceled int
	tx, _ := db.Begin()
	for i := 0; i < 300; i++ {
		k := fmt.Sprintf("order-%03d", i)
		// 延迟 1–30 秒，模拟“下单后 N 秒关单/提醒”。
		// 到期时刻由 MySQL 自己算（DATE_ADD(NOW(3), …)），不拿 Go 的时钟去拼字符串：
		// 一旦容器时区和进程时区不一致，写进去的 due_at 会和 NOW() 差 8 小时，任务永远不到期。
		delaySec := 1 + r.Intn(30)
		// 其中 20 条：用户付款了，立刻取消提醒
		st := "pending"
		if i%15 == 0 {
			st = "canceled"
			canceled++
		}
		if _, err := tx.Exec(
			"INSERT INTO delay_task(biz_key, due_at, status, payload) VALUES(?,DATE_ADD(NOW(3), INTERVAL ? SECOND),?,?)",
			k, delaySec, st, fmt.Sprintf("close-order:%s", k)); err != nil {
			panic(err)
		}
	}
	if err := tx.Commit(); err != nil {
		panic(err)
	}
	fmt.Printf("已灌 300 条任务（延迟 1–30 秒），其中 %d 条在灌入时就取消\n", canceled)

	// 打印几条样本，说明“表里长什么样”
	rows, _ := db.Query("SELECT biz_key, due_at, status FROM delay_task ORDER BY id LIMIT 3")
	defer rows.Close()
	for rows.Next() {
		var k, st string
		var due time.Time
		rows.Scan(&k, &due, &st)
		fmt.Printf("  样本：%s due_at=%s status=%s\n", k, due.Format("15:04:05.000"), st)
	}
}

// worker：这才是“扫描表”的全部难点——怎么领、怎么防重、崩了怎么办
func worker(db *sql.DB, batch int, interval, runFor, crashAfter time.Duration, crashGap bool) {
	start := time.Now()
	handled, claimedTotal := 0, 0

	for time.Since(start) < runFor {
		// 1) 领取：一条 SQL 同时做“筛选到期 + 跳过别人锁住的行 + 打租约”
		//    SKIP LOCKED 是 MySQL 8.0 的语法：别的 worker 锁住的行直接跳过，不会互相等
		tx, err := db.Begin()
		if err != nil {
			panic(err)
		}
		//    “或租约过期”这半句就是崩溃恢复：上一个 worker 领走没做完就死了，
		//    30 秒租约到期后，这些 running 的行会重新出现在这里。
		rows, err := tx.Query(`
SELECT id, biz_key, payload FROM delay_task
 WHERE (status = 'pending' AND due_at <= NOW(3))
    OR (status = 'running' AND lease_until < NOW(3))
 ORDER BY due_at LIMIT ?
 FOR UPDATE SKIP LOCKED`, batch)
		if err != nil {
			tx.Rollback()
			panic(err)
		}
		var ids []int64
		var keys, payloads []string
		for rows.Next() {
			var id int64
			var k, p string
			rows.Scan(&id, &k, &p)
			ids = append(ids, id)
			keys = append(keys, k)
			payloads = append(payloads, p)
		}
		rows.Close()
		if len(ids) == 0 {
			tx.Rollback()
			time.Sleep(interval)
			continue
		}
		// 2) 打租约：30 秒内这条归我；进程挂了，租约过期后别人能重新领
		q := "UPDATE delay_task SET status='running', lease_until=DATE_ADD(NOW(3), INTERVAL 30 SECOND) WHERE id IN ("
		for i := range ids {
			if i > 0 {
				q += ","
			}
			q += "?"
		}
		q += ")"
		if _, err := tx.Exec(q, toArgs(ids)...); err != nil {
			tx.Rollback()
			panic(err)
		}
		if err := tx.Commit(); err != nil {
			panic(err)
		}
		claimedTotal += len(ids)

		// 3) 执行副作用：幂等键在 delivered 上，重复执行只会把 attempts 加一
		for i := range ids {
			if !crashGap && crashAfter > 0 && time.Since(start) > crashAfter {
				// 模拟 kill -9：租约已打、副作用没做完就没了
				fmt.Printf("[worker] 处理到 %s 时模拟崩溃（exit 9），此时已领取未完成的还有 %d 条\n",
					keys[i], len(ids)-i)
				os.Exit(9)
			}
			if _, err := db.Exec(`INSERT INTO delivered(biz_key, payload, first_at) VALUES(?,?,NOW(3))
			                      ON DUPLICATE KEY UPDATE attempts = attempts + 1`, keys[i], payloads[i]); err != nil {
				panic(err)
			}
			// 最容易出事的就是这条缝：副作用写完了、状态还没改成 done，进程没了。
			// 租约到期后这条会被重新领取、副作用再执行一次 —— 只有幂等键能挡住第二次。
			if crashGap && crashAfter > 0 && time.Since(start) > crashAfter {
				fmt.Printf("[worker] %s 的副作用已写入、状态还是 running，此刻崩溃（exit 9）\n", keys[i])
				os.Exit(9)
			}
			if _, err := db.Exec("UPDATE delay_task SET status='done', fired_at=NOW(3) WHERE id=?", ids[i]); err != nil {
				panic(err)
			}
			handled++
		}
	}
	fmt.Printf("[worker] 本轮领取 %d 条，完成 %d 条\n", claimedTotal, handled)
}

func toArgs(ids []int64) []any {
	out := make([]any, len(ids))
	for i, v := range ids {
		out[i] = v
	}
	return out
}

// cancel：到期前取消合法；已经到期的拒绝取消（它可能已经被领取）
func cancel(db *sql.DB, key string) {
	res, err := db.Exec("UPDATE delay_task SET status='canceled' WHERE biz_key=? AND status IN ('pending') AND due_at > NOW(3)", key)
	if err != nil {
		panic(err)
	}
	n, _ := res.RowsAffected()
	fmt.Printf("[cancel] %s → 影响 %d 行（0 行表示它已过期或已被领取，取消失败）\n", key, n)
}

// verify：把结果摊开——状态分布、投递次数、重复、延迟
func verify(db *sql.DB) {
	fmt.Println("== 状态分布 ==")
	rows, err := db.Query("SELECT status, COUNT(*) FROM delay_task GROUP BY status")
	if err != nil {
		panic(err)
	}
	for rows.Next() {
		var st string
		var n int
		rows.Scan(&st, &n)
		fmt.Printf("  %-8s %d 条\n", st, n)
	}
	rows.Close()

	var deliveredRows, attemptsSum int
	// SUM() 返回 DECIMAL，直接扫进 int 会失败（错误还被吞掉，结果是 0），所以显式 CAST
	if err := db.QueryRow("SELECT COUNT(*), CAST(COALESCE(SUM(attempts),0) AS SIGNED) FROM delivered").
		Scan(&deliveredRows, &attemptsSum); err != nil {
		panic(err)
	}
	fmt.Printf("\n== 投递结果 ==\n")
	fmt.Printf("  delivered 行数 %d，总投递次数 %d（差 %d 次就是重复投递被幂等键吃掉）\n",
		deliveredRows, attemptsSum, attemptsSum-deliveredRows)

	var canceledLeak int
	db.QueryRow(`SELECT COUNT(*) FROM delivered d JOIN delay_task t ON t.biz_key=d.biz_key
	             WHERE t.status='canceled'`).Scan(&canceledLeak)
	fmt.Printf("  已取消却仍被投递：%d 条\n", canceledLeak)

	// 延迟分布：实际执行时刻 - 到期时刻
	rows, err = db.Query("SELECT TIMESTAMPDIFF(MICROSECOND, due_at, fired_at)/1000 FROM delay_task WHERE status='done' ORDER BY due_at")
	if err != nil {
		panic(err)
	}
	var delays []float64
	for rows.Next() {
		var ms float64
		rows.Scan(&ms)
		delays = append(delays, ms)
	}
	rows.Close()
	if len(delays) > 0 {
		sort.Float64s(delays)
		sum := 0.0
		for _, d := range delays {
			sum += d
		}
		fmt.Printf("\n== 到期 → 实际执行的延迟（%d 条）==\n", len(delays))
		fmt.Printf("  平均 %.0fms / 中位 %.0fms / 最大 %.0fms\n",
			sum/float64(len(delays)), delays[len(delays)/2], delays[len(delays)-1])
	}
}
