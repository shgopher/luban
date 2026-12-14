// 生产版：用真实 MySQL 8.0.46 的租约表演示「延迟有界才能用超时判定」。
// 三个候选者 n1/n2/n3 按超时先后尝试抢租约；延迟超过超时就放弃判定。
// 场景与原理版同一套判定规则，延迟数值是另一组量纲（说明见 README）。
package main

import (
	"database/sql"
	"flag"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

const (
	defaultDSN = "root:luban249Qa@tcp(127.0.0.1:13350)/lab224?parseTime=true"
	leaseMS    = 3000 // 租约有效期，毫秒
)

var tableNameRE = regexp.MustCompile(`^[a-z0-9_]+$`)

type scenario struct {
	name     string
	delay    int   // 消息延迟，毫秒；GST 前大于超时，GST 后小于超时
	timeouts []int // 三个候选者的超时，毫秒
}

func main() {
	dsn := flag.String("dsn", os.Getenv("LUBAN224_DSN"), "MySQL DSN，也可用环境变量 LUBAN224_DSN")
	table := flag.String("table", "leader_lease_224", "租约表名（只用来演示失败路径）")
	dryRun := flag.Bool("dry-run", false, "只打印将要执行的 SQL，不连库、不写库")
	flag.Parse()

	if !tableNameRE.MatchString(*table) {
		fmt.Fprintln(os.Stderr, "table 只允许小写字母、数字与下划线")
		os.Exit(3)
	}
	if *dsn == "" {
		*dsn = defaultDSN
	}
	if *dryRun {
		fmt.Printf("dry-run: CREATE DATABASE IF NOT EXISTS lab224;\n")
		fmt.Printf("dry-run: CREATE TABLE IF NOT EXISTS leader_lease_224 (slot, term, leader, lease_until);\n")
		fmt.Printf("dry-run: SELECT term, leader, lease_until FROM %s WHERE slot=1;\n", *table)
		fmt.Printf("dry-run: UPDATE %s SET term=term+1, leader=?, lease_until=? WHERE slot=1 AND lease_until < ?;\n", *table)
		fmt.Println("dry-run: 未连接数据库，未写任何行")
		return
	}

	db, err := sql.Open("mysql", *dsn)
	if err != nil {
		fmt.Fprintf(os.Stderr, "open: %v\n", err)
		os.Exit(2)
	}
	defer db.Close()
	db.SetConnMaxLifetime(time.Minute)

	if err := setup(db, *dsn); err != nil {
		fmt.Fprintf(os.Stderr, "setup: %v\n", err)
		os.Exit(2)
	}

	scenarios := []scenario{
		{"GST 前：延迟 300ms，超时 150/220/280ms", 300, []int{150, 220, 280}},
		{"GST 后：延迟 20ms，超时 150/220/280ms", 20, []int{150, 220, 280}},
		{"GST 后固定超时：延迟 20ms，超时 150/150/150ms", 20, []int{150, 150, 150}},
	}
	for _, s := range scenarios {
		fmt.Printf("=== %s ===\n", s.name)
		winner, term, decisions, err := runScenario(db, *table, s)
		if err != nil {
			fmt.Fprintf(os.Stderr, "run: %v\n", err)
			os.Exit(3)
		}
		fmt.Printf("结果：decisions=%d winner=%s term=%d\n\n", decisions, winner, term)
	}
}

// setup 只创建固定表名的租约表；-table 用来注入「表不存在」的失败路径。
func setup(db *sql.DB, dsn string) error {
	root := dsn[:strings.LastIndex(dsn, "/")+1]
	rootDB, err := sql.Open("mysql", root)
	if err != nil {
		return err
	}
	defer rootDB.Close()
	if _, err := rootDB.Exec("CREATE DATABASE IF NOT EXISTS lab224"); err != nil {
		return err
	}
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS leader_lease_224 (
		slot TINYINT PRIMARY KEY,
		term INT NOT NULL,
		leader VARCHAR(16) NOT NULL,
		lease_until BIGINT NOT NULL
	)`)
	if err != nil {
		return err
	}
	_, err = db.Exec("INSERT IGNORE INTO leader_lease_224 (slot, term, leader, lease_until) VALUES (1, 0, '', 0)")
	return err
}

func runScenario(db *sql.DB, table string, s scenario) (string, int, int, error) {
	if _, err := db.Exec("UPDATE leader_lease_224 SET term=0, leader='', lease_until=0 WHERE slot=1"); err != nil {
		return "", 0, 0, err
	}
	winner, term, decisions := "none", 0, 0
	for i, timeout := range s.timeouts {
		name := fmt.Sprintf("n%d", i+1)
		var curTerm int
		var curLeader string
		var until int64
		q := fmt.Sprintf("SELECT term, leader, lease_until FROM %s WHERE slot=1", table)
		if err := db.QueryRow(q).Scan(&curTerm, &curLeader, &until); err != nil {
			return "", 0, 0, err
		}
		t := int64(timeout) // 模拟时钟，避免真实时间让回显漂移
		if s.delay > timeout {
			fmt.Printf("%s attempt t=%3dms too_slow=1 (delay=%dms > timeout=%dms) winner=none\n",
				name, t, s.delay, timeout)
			continue
		}
		if until > t {
			fmt.Printf("%s attempt t=%3dms lease_held_by=%s\n", name, t, curLeader)
			continue
		}
		u := fmt.Sprintf("UPDATE %s SET term=term+1, leader=?, lease_until=? WHERE slot=1 AND lease_until < ?", table)
		res, err := db.Exec(u, name, t+leaseMS, t)
		if err != nil {
			return "", 0, 0, err
		}
		rows, _ := res.RowsAffected()
		if rows == 1 {
			term = curTerm + 1
			winner = name
			decisions++
			fmt.Printf("%s attempt t=%3dms won=1 term=%d\n", name, t, term)
		}
	}
	return winner, term, decisions, nil
}
