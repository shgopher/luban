// 48.4 Leader 选举 · 生产版：MySQL 租约 + term/fencing
//
// 两个场景：
//
//	-scenario=lease  四个客户端动作：A 抢主、B 抢不到、A 暂停、B 接管、A 的旧 term 被拒
//	-scenario=clock  应用时钟与数据库时钟差 8 小时，租约「还没开始就过期」
//
// 依赖：MySQL 8.0，库 luban484，账号 root 空密码。
// 用法见同目录 README.md，所有输出均为真实回显。
package main

import (
	"database/sql"
	"flag"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

const (
	leaseName = "order-worker"
	leaseTTL  = 5 // 秒
)

var (
	t0 = time.Now()
	mu sync.Mutex
)

func logf(format string, a ...any) {
	mu.Lock()
	defer mu.Unlock()
	fmt.Printf("[%6dms] ", time.Since(t0).Milliseconds())
	fmt.Printf(format+"\n", a...)
}

func open(loc string) *sql.DB {
	dsn := fmt.Sprintf("root:@tcp(127.0.0.1:3406)/luban484?parseTime=true&loc=%s", loc)
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		logf("打开连接失败：%v", err)
		os.Exit(1)
	}
	db.SetMaxOpenConns(4)
	if err := db.Ping(); err != nil {
		logf("连不上 MySQL：%v", err)
		os.Exit(1)
	}
	return db
}

func must(db *sql.DB, q string, args ...any) sql.Result {
	r, err := db.Exec(q, args...)
	if err != nil {
		logf("SQL 失败：%v\nSQL: %s", err, q)
		os.Exit(1)
	}
	return r
}

func setup(db *sql.DB) {
	must(db, `DROP TABLE IF EXISTS leader_lease`)
	must(db, `DROP TABLE IF EXISTS orders`)
	must(db, `CREATE TABLE leader_lease (
  name       VARCHAR(64) PRIMARY KEY,
  holder     VARCHAR(64) NOT NULL,
  term       BIGINT      NOT NULL,
  expires_at DATETIME(3) NOT NULL
) ENGINE=InnoDB`)
	must(db, `CREATE TABLE orders (
  id        BIGINT PRIMARY KEY,
  note      VARCHAR(64) NOT NULL,
  last_term BIGINT      NOT NULL
) ENGINE=InnoDB`)
	must(db, `INSERT INTO orders(id, note, last_term) VALUES (42, 'init', 1)`)
}

func dbNow(db *sql.DB) string {
	var s string
	if err := db.QueryRow(`SELECT DATE_FORMAT(NOW(3), '%H:%i:%s.%f')`).Scan(&s); err != nil {
		return "?"
	}
	return s[:12]
}

// campaign 按「接管过期 → 首次插入 → 回读」三步竞选，返回 (term, 是否当选)。
func campaign(db *sql.DB, holder string) (int64, bool) {
	// 1) 只有过期才允许改，条件本身就是互斥
	r := must(db, `UPDATE leader_lease
SET holder = ?, term = term + 1, expires_at = NOW(3) + INTERVAL ? SECOND
WHERE name = ? AND expires_at < NOW(3)`, holder, leaseTTL, leaseName)
	if n, _ := r.RowsAffected(); n == 1 {
		return readTerm(db, holder)
	}

	// 2) 首次插入：主键冲突说明别人正持有
	r = must(db, `INSERT IGNORE INTO leader_lease(name, holder, term, expires_at)
VALUES (?, ?, 1, NOW(3) + INTERVAL ? SECOND)`, leaseName, holder, leaseTTL)
	if n, _ := r.RowsAffected(); n == 1 {
		return 1, true
	}

	// 3) 影响行数为 0 不等于落选：可能本来就是我持有
	return readTerm(db, holder)
}

func readTerm(db *sql.DB, holder string) (int64, bool) {
	var term int64
	err := db.QueryRow(`SELECT term FROM leader_lease
WHERE name = ? AND holder = ? AND expires_at > NOW(3)`, leaseName, holder).Scan(&term)
	if err != nil {
		return 0, false
	}
	return term, true
}

// renew 续约：必须带 holder 条件，并且要求尚未过期。
// 返回 0 行就意味着「我已经不是 leader」，调用方必须立刻停写。
func renew(db *sql.DB, holder string) (int64, error) {
	r, err := db.Exec(`UPDATE leader_lease
SET expires_at = NOW(3) + INTERVAL ? SECOND
WHERE name = ? AND holder = ? AND expires_at > NOW(3)`, leaseTTL, leaseName, holder)
	if err != nil {
		return 0, err
	}
	return r.RowsAffected()
}

// writeOrder 业务写入。fence=true 时带单调条件 last_term < term。
func writeOrder(db *sql.DB, note string, term int64, fence bool) (int64, error) {
	if !fence {
		r, err := db.Exec(`UPDATE orders SET note = ? WHERE id = 42`, note)
		if err != nil {
			return 0, err
		}
		return r.RowsAffected()
	}
	r, err := db.Exec(`UPDATE orders SET note = ?, last_term = ?
WHERE id = 42 AND last_term < ?`, note, term, term)
	if err != nil {
		return 0, err
	}
	return r.RowsAffected()
}

func readOrder(db *sql.DB) (string, int64) {
	var note string
	var term int64
	_ = db.QueryRow(`SELECT note, last_term FROM orders WHERE id = 42`).Scan(&note, &term)
	return note, term
}

func main() {
	scenario := flag.String("scenario", "lease", "lease | clock")
	pauseAfter := flag.Duration("pause-after", 2*time.Second, "A 多久之后停止续约")
	fence := flag.Bool("fence", true, "是否用 fencing 条件保护业务写")
	flag.Parse()

	switch *scenario {
	case "lease":
		leaseScenario(*pauseAfter, *fence)
	case "clock":
		clockScenario()
	default:
		fmt.Fprintf(os.Stderr, "未知 scenario %q\n", *scenario)
		os.Exit(2)
	}
}

func leaseScenario(pauseAfter time.Duration, fence bool) {
	a := open("Local")
	b := open("Local")
	defer a.Close()
	defer b.Close()
	setup(a)

	var tz, now string
	_ = a.QueryRow(`SELECT @@session.time_zone, DATE_FORMAT(NOW(3), '%Y-%m-%d %H:%i:%s')`).Scan(&tz, &now)
	logf("MySQL 已连接，会话 time_zone=%s，库时间 %s；lease TTL=%ds，fencing=%v", tz, now, leaseTTL, fence)

	// A 抢主
	termA, ok := campaign(a, "A")
	if !ok {
		logf("A 竞选失败")
		os.Exit(1)
	}
	logf("A 竞选成功：UPDATE 命中 0 行 → INSERT IGNORE 命中 1 行 → 回读 holder=A term=%d（DB 时间 %s）", termA, dbNow(a))

	// 再抢一次，演示「0 行不等于落选」
	r := must(a, `UPDATE leader_lease SET holder='A', term=term+1, expires_at=NOW(3)+INTERVAL ? SECOND
WHERE name=? AND expires_at < NOW(3)`, leaseTTL, leaseName)
	n, _ := r.RowsAffected()
	t2, ok2 := readTerm(a, "A")
	logf("A 再执行一次接管语句：影响 %d 行，回读 holder=A term=%d 有效=%v（0 行只是「没过期」）", n, t2, ok2)

	// B 抢主
	resB, okB := campaign(b, "B")
	if okB {
		logf("B 当选（不该发生）：term=%d", resB)
	} else {
		var holder string
		var term int64
		_ = b.QueryRow(`SELECT holder, term FROM leader_lease WHERE name=?`, leaseName).Scan(&holder, &term)
		logf("B 竞选失败：三条语句都没改到行，回读 holder=%s term=%d → B 退出等待", holder, term)
	}

	// A 续约两轮
	for i := 0; i < 2; i++ {
		time.Sleep(time.Second)
		rows, err := renew(a, "A")
		if err != nil || rows != 1 {
			logf("A 续约异常：rows=%d err=%v", rows, err)
			break
		}
		logf("A 续约成功：expires_at = NOW(3) + 5s（DB 时间 %s）", dbNow(a))
	}

	// A 暂停：停止续约，等价于进程被冻住
	time.Sleep(pauseAfter)
	var stopped atomic.Bool
	stopped.Store(true)
	logf("A 停止续约（模拟 STW / VM 迁移）；租约将在 5s 后过期")

	// B 轮询接管
	var termB int64
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(200 * time.Millisecond)
		if t, ok := campaign(b, "B"); ok {
			termB = t
			break
		}
	}
	if termB == 0 {
		logf("B 接管超时")
		os.Exit(1)
	}
	logf("B 接管成功：term=%d（比 A 的 %d 大 1），DB 时间 %s", termB, termA, dbNow(b))

	// B 写业务
	rows, err := writeOrder(b, fmt.Sprintf("job-by-B-term-%d", termB), termB, fence)
	if err != nil {
		logf("B 写业务失败：%v", err)
		os.Exit(1)
	}
	note, lt := readOrder(b)
	logf("B 写 orders/42（term=%d）→ 影响 %d 行，现在 note=%s last_term=%d", termB, rows, note, lt)

	// A 恢复：本地仍记着 termA
	if stopped.Load() {
		logf("A 恢复执行：它仍以为自己持有 term=%d", termA)
	}
	rows, err = writeOrder(a, fmt.Sprintf("job-by-A-term-%d", termA), termA, fence)
	if err != nil {
		logf("A 写业务报错：%v", err)
		os.Exit(1)
	}
	note, lt = readOrder(a)
	if rows == 0 {
		logf("A 写 orders/42（term=%d）→ 影响 0 行，被 fencing 拒绝；现在 note=%s last_term=%d", termA, note, lt)
	} else {
		logf("A 写 orders/42（term=%d）→ 影响 %d 行；现在 note=%s last_term=%d", termA, rows, note, lt)
	}

	// 对照：把 fencing 条件去掉，同一条旧 term 的写会怎么样
	rows, err = writeOrder(a, fmt.Sprintf("job-by-A-term-%d-nofence", termA), termA, false)
	if err != nil {
		logf("对照写失败：%v", err)
		os.Exit(1)
	}
	note, lt = readOrder(a)
	logf("对照（去掉 last_term 条件）：A 的写影响 %d 行，现在 note=%s last_term=%d", rows, note, lt)

	// 续约失败后仍写会怎样：直接拿过期租约续约，看返回 0 行
	rows, err = renew(a, "A")
	if err != nil {
		logf("A 用过期租约续约：err=%v", err)
	} else {
		logf("A 用过期租约续约：影响 %d 行 → 0 行就是「我已经不是 leader」，必须停写", rows)
	}
}

// clockScenario：应用容器用 UTC，数据库会话时区 +08:00。
// 应用把 time.Now() 写进 expires_at，数据库按自己的 NOW(3) 判断，差 8 小时。
func clockScenario() {
	app := open("UTC") // 模拟「应用进程跑在 UTC 容器里」
	defer app.Close()
	setup(app)
	must(app, `DELETE FROM leader_lease`)

	appNow := time.Now().UTC()
	_, err := app.Exec(`INSERT INTO leader_lease(name, holder, term, expires_at) VALUES (?, 'A', 1, ?)`,
		leaseName, appNow.Add(leaseTTL*time.Second))
	if err != nil {
		logf("写入失败：%v", err)
		os.Exit(1)
	}
	logf("应用（UTC）写入：holder=A term=1 expires_at=%s", appNow.Add(leaseTTL*time.Second).Format("2006-01-02 15:04:05.000"))

	var holder, exp, now, left string
	err = app.QueryRow(`SELECT holder, DATE_FORMAT(expires_at,'%Y-%m-%d %H:%i:%s'),
DATE_FORMAT(NOW(3),'%Y-%m-%d %H:%i:%s'),
TIMESTAMPDIFF(SECOND, NOW(3), expires_at)
FROM leader_lease WHERE name=?`, leaseName).Scan(&holder, &exp, &now, &left)
	if err != nil {
		logf("回读失败：%v", err)
		os.Exit(1)
	}
	logf("数据库（+08:00）看到：holder=%s expires_at=%s NOW=%s 剩余=%ss", holder, exp, now, left)
	logf("剩余为负 → 任何竞争者执行「过期才改」都会立刻成功，租约形同废纸")
}
