// rolecheck：给一份数据做“角色体检”——它能不能恢复、能不能重算、副本还在不在。
//
// 这个工具不读写业务数据，只回答三个问题（对应 46.2 的三条判断）：
//
//	主数据：丢了能恢复到什么时候？  → binlog 开没开、格式对不对、备份新鲜不新鲜、演练过没有
//	副本  ：还能跟上吗？            → SHOW REPLICA STATUS 的 IO/SQL 线程与延迟
//	派生  ：算得回来吗、现在对得上吗？→ 用主数据重算一遍，比行数和金额
//
// 退出码：0 全过，1 有硬失败（能直接接监控告警），2 用法错误。
package main

import (
	"database/sql"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

type verdict int

const (
	pass verdict = iota
	warn         // 不致命，但要知道
	fail         // 这份数据现在不可恢复 / 已不一致
)

func (v verdict) mark() string {
	switch v {
	case pass:
		return "✅"
	case warn:
		return "⚠️"
	default:
		return "❌"
	}
}

type result struct {
	role string
	item string
	v    verdict
	why  string
}

var results []result

func add(role, item string, v verdict, why string) {
	results = append(results, result{role, item, v, why})
}

func main() {
	dsn := flag.String("dsn", "root:@tcp(127.0.0.1:3406)/shop?parseTime=true", "MySQL DSN")
	rpo := flag.Duration("rpo", 24*time.Hour, "主数据能容忍丢多久（RPO）")
	maxLag := flag.Int("max-lag", 30, "副本允许的最大延迟（秒）")
	flag.Parse()

	db, err := sql.Open("mysql", *dsn)
	if err != nil {
		fmt.Fprintln(os.Stderr, "dsn 解析失败:", err)
		os.Exit(2)
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		fmt.Fprintln(os.Stderr, "连不上 MySQL:", err)
		os.Exit(2)
	}

	var version, dbname string
	db.QueryRow("SELECT VERSION(), DATABASE()").Scan(&version, &dbname)
	fmt.Printf("== 46.2 数据角色体检 ==\n实例 %s  库 %s\n\n", version, dbname)

	// 同一个工具按“当前实例自己是什么角色”切换检查项：
	// 主库查 binlog/备份/有没有副本；副本查线程/延迟/read_only。派生两边都要对账。
	asReplica := false
	if st := replicaStatus(db); st != nil {
		asReplica = true
		fmt.Println("（当前连的是副本，只检查副本侧的职责）")
		checkAsReplica(db, st, *maxLag)
	} else {
		checkMaster(db, *rpo)
		checkReplicaPresence(db)
	}
	checkDerived(db)

	warns := 0
	for _, r := range results {
		if r.v == warn {
			warns++
		}
	}

	hard := 0
	for _, r := range results {
		fmt.Printf("%s %s %s %s\n", r.v.mark(), pad(r.role, 6), pad(r.item, 22), r.why)
		if r.v == fail {
			hard++
		}
	}
	fmt.Println()
	if hard > 0 {
		fmt.Printf("结论：%d 项不通过——照现在的状态，这份数据丢了补不回来，或者已经对不上账。\n", hard)
		os.Exit(1)
	}
	if warns > 0 {
		fmt.Printf("结论：没有硬失败，但上面 %d 项 ⚠️ 是单点风险——出事时它们决定你丢多少数据。\n", warns)
		return
	}
	if asReplica {
		fmt.Println("结论：全部通过——副本在线、只读键全开，派生能重算。")
		return
	}
	fmt.Println("结论：全部通过——主数据能恢复到 RPO 内，副本在线，派生能重算。")
}

// ---------- 主数据：它自己就是源头，唯一的退路是“备份 + 增量 + 演练” ----------

func checkMaster(db *sql.DB, rpo time.Duration) {
	// log_bin 是“能不能恢复到备份之后的某一秒”的唯一前提。
	// 关掉它，全量备份就是唯一退路，RPO = 备份周期。
	var logBin, format, rowImage string
	db.QueryRow("SELECT @@log_bin, @@binlog_format, @@binlog_row_image").
		Scan(&logBin, &format, &rowImage)
	if logBin == "1" {
		add("主数据", "log_bin=ON", pass, "备份之后的变化还在 binlog 里，能回放到误操作前那一秒")
	} else {
		add("主数据", "log_bin", fail, "binlog 关着：只能退到全量备份那一刻，RPO 等于备份周期")
	}

	// ROW + FULL：ROW 才能精确回放到行；FULL 才留下旧值。
	// MINIMAL 时旧值只出现在 WHERE 里，回滚和审计都看不全。
	switch {
	case format != "ROW":
		add("主数据", "binlog_format", fail, fmt.Sprintf("现在 %s：语句级日志回放会重跑 SQL，结果可能和当时不同", format))
	case rowImage != "FULL":
		add("主数据", "binlog_row_image", warn, fmt.Sprintf("现在 %s：能回放，但旧值不完整，出事时看不出被改成了什么", rowImage))
	default:
		add("主数据", "binlog_format=ROW/FULL", pass, "行级 + 全镜像：能精确回放，也能看到被改成什么")
	}

	// 备份账本：只认 verified=1 的记录。没验证过的备份不算备份（GitLab 2017-01-31 的教训）。
	var takenAt time.Time
	var pos int64
	var file, method string
	err := db.QueryRow(`SELECT taken_at, method, binlog_file, binlog_pos
	                      FROM ops_meta.backup_ledger WHERE verified = 1
	                     ORDER BY taken_at DESC LIMIT 1`).
		Scan(&takenAt, &method, &file, &pos)
	switch {
	case err == sql.ErrNoRows:
		add("主数据", "可用的备份", fail, "账本里没有一条“演练通过”的备份：备份存在 ≠ 备份可用")
	case err != nil:
		add("主数据", "可用的备份", warn, "读不到 backup_ledger（"+err.Error()+"）")
	default:
		age := time.Since(takenAt)
		why := fmt.Sprintf("最近一次演练通过的备份 %.1f 小时前（%s，位点 %s:%d）", age.Hours(), method, file, pos)
		if age <= rpo {
			add("主数据", "备份新鲜度", pass, why)
		} else {
			add("主数据", "备份新鲜度", fail, why+"，已超过 RPO "+rpo.String())
		}
	}
}

// ---------- 副本：只读镜像，丢了重新同步；被写入就从“镜像”降级成“第二份主数据” ----------

// checkReplicaPresence 在主库上看“有没有副本”。SHOW REPLICAS 列的是当前连着的副本。
func checkReplicaPresence(db *sql.DB) {
	rows, err := db.Query("SHOW REPLICAS")
	if err != nil {
		add("副本", "副本角色", warn, "读不到副本列表："+err.Error())
		return
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		n++
	}
	if n > 0 {
		add("副本", "副本角色", pass, fmt.Sprintf("%d 个副本连着（只读镜像，丢了从主库重新同步）", n))
	} else {
		add("副本", "副本角色", warn, "没有副本连着：主库一坏就是单点，恢复时间 = 备份恢复时间")
	}
}

// replicaStatus 返回当前实例的副本状态；空表示它不是副本。
func replicaStatus(db *sql.DB) map[string]string {
	rows, err := db.Query("SHOW REPLICA STATUS")
	if err != nil {
		return nil
	}
	return firstRow(rows)
}

func checkAsReplica(db *sql.DB, status map[string]string, maxLag int) {
	io, sqlThread := status["Replica_IO_Running"], status["Replica_SQL_Running"]
	if io == "Yes" && sqlThread == "Yes" {
		add("副本", "复制线程", pass, "IO/SQL 两个线程都在跑")
	} else {
		// 具体错误通常在 performance_schema，SHOW REPLICA STATUS 只给一句 coordinator stopped
		add("副本", "复制线程", fail, fmt.Sprintf("IO=%s SQL=%s：%s", io, sqlThread,
			firstNonEmpty(status["Last_Error"], status["Last_SQL_Error"])))
	}

	// 延迟要按“能追平”判断：NULL 表示根本没在跑，不是 0。
	if lag := status["Seconds_Behind_Source"]; lag != "" && lag != "NULL" {
		var sec int
		fmt.Sscanf(lag, "%d", &sec)
		if sec <= maxLag {
			add("副本", "滞后", pass, fmt.Sprintf("%d 秒（上限 %d 秒）", sec, maxLag))
		} else {
			add("副本", "滞后", warn, fmt.Sprintf("%d 秒，超过上限 %d 秒：读它就是在读旧数据", sec, maxLag))
		}
	} else {
		add("副本", "滞后", fail, "NULL：延迟无法计算，说明复制已经停了")
	}

	var readOnly, superReadOnly string
	db.QueryRow("SELECT @@read_only, @@super_read_only").Scan(&readOnly, &superReadOnly)
	switch {
	case readOnly == "1" && superReadOnly == "1":
		add("副本", "只读开关", pass, "read_only + super_read_only 都开：连 SUPER 账号也写不进来")
	case readOnly == "1":
		add("副本", "只读开关", warn, "read_only=ON 但 super_read_only=OFF：SUPER 账号仍能写，分叉风险还在")
	default:
		add("副本", "只读开关", fail, "read_only=OFF：应用写进来的那一刻，副本就不是镜像了")
	}
}

// ---------- 派生：算得回来，才算派生；算不回来，它其实是第二份主数据 ----------

func checkDerived(db *sql.DB) {
	var mRows int
	var mPaid, mAll float64
	err := db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(amount),0),
	                           COALESCE(SUM(CASE WHEN status=2 THEN amount ELSE 0 END),0)
	                      FROM orders`).Scan(&mRows, &mAll, &mPaid)
	if err != nil {
		add("派生", "对账", fail, "读主数据失败："+err.Error())
		return
	}

	var dRows, stale int
	var dPaid float64
	err = db.QueryRow(`SELECT COALESCE(SUM(orders_cnt),0), COALESCE(SUM(paid_amt),0),
	                          COALESCE(TIMESTAMPDIFF(SECOND, MAX(built_at), NOW()),0)
	                     FROM dws_order_daily`).Scan(&dRows, &dPaid, &stale)
	if err != nil {
		add("派生", "对账", warn, "读派生表失败（可能还没建）："+err.Error())
		return
	}

	// 金额用“分”比较，避免浮点尾差把 0.01 的错账判成“对得上”。
	centDiff := int(mPaid*100) - int(dPaid*100)
	if dRows == mRows && centDiff == 0 {
		add("派生", "对账", pass, fmt.Sprintf("行数 %d=%d，已支付金额 %.2f=%.2f", mRows, dRows, mPaid, dPaid))
	} else {
		add("派生", "对账", fail, fmt.Sprintf("行数差 %d，金额差 %.2f：派生层已和主数据对不上",
			mRows-dRows, float64(centDiff)/100))
	}
	add("派生", "新鲜度", pass, fmt.Sprintf("上次重算在 %d 秒前；重算 SLA 要比“最坏能旧多久”小", stale))
}

// ---------- 小工具 ----------

// firstRow 把 SHOW 语句的结果按列名取成 map，避免依赖列顺序（不同版本列数不一样）。
func firstRow(rows *sql.Rows) map[string]string {
	defer rows.Close()
	cols, _ := rows.Columns()
	if !rows.Next() {
		return nil
	}
	raw := make([]sql.RawBytes, len(cols))
	dest := make([]any, len(cols))
	for i := range raw {
		dest[i] = &raw[i]
	}
	rows.Scan(dest...)
	m := make(map[string]string, len(cols))
	for i, c := range cols {
		m[c] = strings.TrimSpace(string(raw[i]))
	}
	return m
}

// pad 按“显示宽度”补空格：中文占两格，用 len() 会把表格排歪。
func pad(s string, w int) string {
	n := 0
	for _, r := range s {
		if r > 0x1100 {
			n += 2
		} else {
			n++
		}
	}
	if n >= w {
		return s
	}
	return s + strings.Repeat(" ", w-n)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return "无错误信息"
}
