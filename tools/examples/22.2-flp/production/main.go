package main

// 生产版：真实 MySQL 8.0.46 里的“换假设”演示。
// 原理版证明异步 + 崩溃 + 确定性无法两全；这里引入两条工程假设：
//   1) 部分同步：租约 300ms，超过截止时刻才允许换主；
//   2) fencing token：每次换主 epoch 加一，旧 epoch 的写入被挡住。
// 这不是完整 Raft/Paxos，只是把“怎么换假设”落成可抄、可验、可退的程序。

import (
	"database/sql"
	"flag"
	"fmt"
	"os"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

const ddlLease = `CREATE TABLE IF NOT EXISTS flp222_lease (
  id TINYINT PRIMARY KEY, epoch BIGINT NOT NULL, holder VARCHAR(32) NOT NULL,
  value INT NOT NULL, deadline DATETIME(3) NOT NULL
) ENGINE=InnoDB`
const ddlDecision = `CREATE TABLE IF NOT EXISTS flp222_decision (
  id TINYINT PRIMARY KEY, epoch BIGINT NOT NULL, holder VARCHAR(32) NOT NULL, value INT NOT NULL
) ENGINE=InnoDB`

func main() {
	dsn := flag.String("dsn", os.Getenv("FLP_DSN"), "MySQL DSN（也可设环境变量 FLP_DSN）")
	seed := flag.Bool("seed", false, "建表并把本实验自有表复位到 epoch=0")
	holder := flag.String("holder", "A", "本轮申请租约的节点名")
	value := flag.Int("value", 1, "本轮提议值（0 或 1）")
	wait := flag.Int("wait-ms", 0, "申请前等待多少毫秒（模拟对方慢 / 网络延迟）")
	lease := flag.Int("lease-ms", 300, "租约时长（毫秒）")
	stale := flag.Int("stale-epoch", 0, "用旧 epoch 直接写决定，演示 fencing 拒绝（0=不用）")
	dry := flag.Bool("dry-run", false, "只打印计划，不连库、不写库")
	flag.Parse()

	if *dry {
		fmt.Println("DRY-RUN：不连库、不写库。")
		fmt.Println("1) CREATE TABLE IF NOT EXISTS flp222_lease / flp222_decision")
		fmt.Println("2) -seed 用 UPSERT 把自有表复位到 epoch=0，不删任何既有表")
		fmt.Println("3) -holder A -value 1：租约未过期则放弃 rc=4；过期则 epoch 加一并写决定")
		fmt.Println("4) -wait-ms 400 -holder B -value 0：等过 300ms 租约后换主，epoch 再加一")
		fmt.Println("5) -stale-epoch 1：旧 token 写入被拒 rc=3")
		fmt.Println("回退：本实验只写自己的 flp222_* 两张表；重跑 -seed 可复位，不删任何既有对象。")
		return
	}
	if *dsn == "" {
		fmt.Println("ERR 缺少 DSN：请设置 FLP_DSN 或传 -dsn")
		os.Exit(2)
	}
	db, err := sql.Open("mysql", *dsn)
	if err != nil {
		fmt.Println("ERR DSN 解析失败：", err)
		os.Exit(2)
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		fmt.Println("ERR 连不上 MySQL：", err)
		os.Exit(2)
	}
	if *seed {
		if err := seedTables(db); err != nil {
			fmt.Println("ERR 建表 / 复位失败：", err)
			os.Exit(5)
		}
		fmt.Println("已建表并复位：flp222_lease epoch=0 holder=none；flp222_decision epoch=0")
		return
	}
	if *stale > 0 {
		rc, err := staleWrite(db, int64(*stale), *holder, *value)
		if err != nil {
			fmt.Println("ERR 陈旧写入被挡：", err)
			os.Exit(rc)
		}
		fmt.Printf("旧 epoch=%d 竟被接受（不应出现）\n", *stale)
		return
	}
	if *wait > 0 {
		time.Sleep(time.Duration(*wait) * time.Millisecond)
	}
	rc, err := acquire(db, *holder, *value, *lease)
	if err != nil {
		fmt.Println("ERR 申请失败：", err)
		os.Exit(rc)
	}
	if rc != 0 {
		os.Exit(rc)
	}
}

func seedTables(db *sql.DB) error {
	for _, ddl := range []string{ddlLease, ddlDecision} {
		if _, err := db.Exec(ddl); err != nil {
			return err
		}
	}
	if _, err := db.Exec(`INSERT INTO flp222_lease(id,epoch,holder,value,deadline)
		VALUES(1,0,'none',0,NOW(3)) ON DUPLICATE KEY UPDATE
		epoch=0, holder='none', value=0, deadline=NOW(3)`); err != nil {
		return err
	}
	_, err := db.Exec(`INSERT INTO flp222_decision(id,epoch,holder,value)
		VALUES(1,0,'none',0) ON DUPLICATE KEY UPDATE epoch=0, holder='none', value=0`)
	return err
}

func acquire(db *sql.DB, holder string, value, leaseMS int) (int, error) {
	tx, err := db.Begin()
	if err != nil {
		return 5, err
	}
	defer tx.Rollback()
	var epoch int64
	var current string
	var active bool
	// 用数据库自己的 NOW(3) 和 deadline 比较，避免客户端与数据库时区不同造成误判。
	err = tx.QueryRow(`SELECT epoch, holder, NOW(3) < deadline FROM flp222_lease WHERE id=1 FOR UPDATE`).
		Scan(&epoch, &current, &active)
	if err != nil {
		return 5, err
	}
	if active && current != holder {
		fmt.Printf("租约仍有效：holder=%s epoch=%d（%dms 租约未到）→ %s 放弃，rc=4\n",
			current, epoch, leaseMS, holder)
		return 4, nil
	}
	newEpoch := epoch + 1
	// leaseMS 已由 flag 解析为整数，拼进 INTERVAL 不会引入字符串注入。
	// MySQL 的 INTERVAL 单位是 MICROSECOND，没有 MILLISECOND；也不接受占位符，故用整数拼接。
	updateSQL := fmt.Sprintf(`UPDATE flp222_lease SET epoch=?, holder=?, value=?,
		deadline=DATE_ADD(NOW(3), INTERVAL %d MICROSECOND) WHERE id=1`, leaseMS*1000)
	if _, err = tx.Exec(updateSQL, newEpoch, holder, value); err != nil {
		return 5, err
	}
	if err = tx.Commit(); err != nil {
		return 5, err
	}
	if rc, err := writeDecision(db, newEpoch, holder, value); err != nil {
		return rc, err
	}
	fmt.Printf("换主成功：holder=%s epoch=%d value=%d lease=%dms（部分同步假设生效）\n",
		holder, newEpoch, value, leaseMS)
	return 0, nil
}

func writeDecision(db *sql.DB, epoch int64, holder string, value int) (int, error) {
	tx, err := db.Begin()
	if err != nil {
		return 5, err
	}
	defer tx.Rollback()
	var stored int64
	if err := tx.QueryRow(`SELECT epoch FROM flp222_decision WHERE id=1 FOR UPDATE`).Scan(&stored); err != nil {
		return 5, err
	}
	if epoch < stored {
		return 3, fmt.Errorf("fencing 拒绝：旧 epoch=%d < 当前 epoch=%d", epoch, stored)
	}
	if _, err := tx.Exec(`UPDATE flp222_decision SET epoch=?, holder=?, value=? WHERE id=1`,
		epoch, holder, value); err != nil {
		return 5, err
	}
	return 0, tx.Commit()
}

func staleWrite(db *sql.DB, epoch int64, holder string, value int) (int, error) {
	return writeDecision(db, epoch, holder, value)
}
