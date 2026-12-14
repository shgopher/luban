// 22.5 生产版：把四条边界的选择写成 MySQL 里可审计的策略行，
// 用唯一键把「两将军的重复确认」降级成「一次落库、重复被挡」。
// 只新建自己的库表；不删任何既有对象。
package main

import (
	"database/sql"
	"fmt"
	"os"

	_ "github.com/go-sql-driver/mysql"
)

const defaultDSN = "root:luban225Qa@tcp(127.0.0.1:13375)/lab225?parseTime=true"

type policy struct {
	name     string
	cap      string // CP 一致性优先 / AP 可用性优先
	replicas int
	quorum   int
	timeout  int // 毫秒
}

func main() {
	dsn := defaultDSN
	if v := os.Getenv("B225_DSN"); v != "" {
		dsn = v
	}
	dry := os.Getenv("B225_DRYRUN") == "1"
	mode := "setup"
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}

	db, err := sql.Open("mysql", dsn)
	if err != nil {
		fmt.Println("DSN 解析失败:", err)
		os.Exit(2)
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		fmt.Println("连库失败:", err)
		os.Exit(2)
	}

	switch mode {
	case "setup":
		setup(db)
	case "demo":
		demo(db, dry)
	default:
		fmt.Println("用法: boundary225 setup | boundary225 demo")
		os.Exit(2)
	}
}

func setup(db *sql.DB) {
	var version string
	if err := db.QueryRow("SELECT VERSION()").Scan(&version); err != nil {
		fmt.Println("读版本失败:", err)
		os.Exit(2)
	}
	fmt.Printf("MySQL %s\n", version)
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS boundary_policy_225 (
			name VARCHAR(32) PRIMARY KEY,
			cap CHAR(2) NOT NULL,
			replicas INT NOT NULL,
			quorum INT NOT NULL,
			timeout_ms INT NOT NULL
		) ENGINE=InnoDB`,
		`CREATE TABLE IF NOT EXISTS transfer_225 (
			idem_key VARCHAR(64) PRIMARY KEY,
			amount INT NOT NULL,
			note VARCHAR(64) NOT NULL
		) ENGINE=InnoDB`,
		`INSERT INTO boundary_policy_225 (name, cap, replicas, quorum, timeout_ms) VALUES
			('资金', 'CP', 3, 2, 150),
			('feed', 'AP', 3, 2, 300)
			ON DUPLICATE KEY UPDATE cap=VALUES(cap), replicas=VALUES(replicas),
				quorum=VALUES(quorum), timeout_ms=VALUES(timeout_ms)`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			fmt.Println("建表/写策略失败:", err)
			os.Exit(2)
		}
	}
	fmt.Println("策略行：资金=CP/3副本/2票/150ms；feed=AP/3副本/2票/300ms")
	fmt.Println("转账表：transfer_225.idem_key 是 PRIMARY KEY（唯一键），重复键会被 MySQL 拒绝")
}

func loadPolicies(db *sql.DB) []policy {
	rows, err := db.Query("SELECT name, cap, replicas, quorum, timeout_ms FROM boundary_policy_225 ORDER BY name")
	if err != nil {
		fmt.Println("读策略失败:", err)
		os.Exit(2)
	}
	defer rows.Close()
	var out []policy
	for rows.Next() {
		var p policy
		if err := rows.Scan(&p.name, &p.cap, &p.replicas, &p.quorum, &p.timeout); err != nil {
			fmt.Println("扫描策略失败:", err)
			os.Exit(2)
		}
		out = append(out, p)
	}
	return out
}

func demo(db *sql.DB, dry bool) {
	fmt.Println("== 从库里读回边界策略（配置就是边界的落点）==")
	for _, p := range loadPolicies(db) {
		fmt.Printf("%s: %s，%d 副本，写需 %d 票，超时 %dms\n", p.name, p.cap, p.replicas, p.quorum, p.timeout)
	}

	// 3 副本切成 2|1：CP 让少数派拒写；AP 两边都写，留下对账线索。
	fmt.Println("== 分区 2|1：同一笔转账走两条路径 ==")
	if dry {
		fmt.Println("[dry-run] 不执行任何 INSERT，下面只演算判定")
		fmt.Println("资金 CP：少数派 1 票 < 2 票 → 拒写（可用性代价）")
		fmt.Println("feed AP：两侧各接受 → 恢复后有 2 行待对账（一致性代价）")
		return
	}

	// CP 路径：多数派写一次成功（ON DUPLICATE 便于重复演示）；少数派达不到 quorum，不写库。
	res, err := db.Exec(`INSERT INTO transfer_225 (idem_key, amount, note) VALUES (?, ?, ?)
		ON DUPLICATE KEY UPDATE note=VALUES(note)`, "pay-1001", 100, "CP多数派")
	if err != nil {
		fmt.Println("CP 写失败:", err)
		os.Exit(2)
	}
	n, _ := res.RowsAffected()
	fmt.Printf("资金 CP：多数派写入 rows=%d；少数派 1<2 票，拒写\n", n)

	// 两将军：同一幂等键重发，由唯一键挡住第二次，而不是产生两笔转账。
	// 用纯 INSERT（不带 ON DUPLICATE）才看得到 MySQL 的 1062。
	_, err = db.Exec("INSERT INTO transfer_225 (idem_key, amount, note) VALUES (?, ?, ?)",
		"pay-1001", 100, "重复确认")
	if err != nil {
		fmt.Printf("重复确认重发：MySQL 拒绝 → %v\n", err)
	} else {
		fmt.Println("重复确认重发：竟然写进去了（幂等键未生效！）")
		os.Exit(3)
	}

	var cnt int
	if err := db.QueryRow("SELECT COUNT(*) FROM transfer_225 WHERE idem_key='pay-1001'").Scan(&cnt); err != nil {
		fmt.Println("对账查询失败:", err)
		os.Exit(2)
	}
	fmt.Printf("对账：pay-1001 实际落库 %d 行（幂等键保证只扣一次）\n", cnt)

	// AP 路径：分区两侧各写一笔，恢复后靠对账发现。ON DUPLICATE 让重跑仍只有两行。
	for _, key := range []string{"feed-2001-A", "feed-2001-B"} {
		if _, err := db.Exec(`INSERT INTO transfer_225 (idem_key, amount, note) VALUES (?, ?, ?)
			ON DUPLICATE KEY UPDATE note=VALUES(note)`, key, 1, "AP分区两侧"); err != nil {
			fmt.Println("AP 写失败:", err)
			os.Exit(2)
		}
	}
	rows, err := db.Query("SELECT idem_key, note FROM transfer_225 WHERE idem_key LIKE 'feed-2001-%' ORDER BY idem_key")
	if err != nil {
		fmt.Println("对账查询失败:", err)
		os.Exit(2)
	}
	defer rows.Close()
	fmt.Println("feed AP：恢复后对账查出：")
	for rows.Next() {
		var key, note string
		if err := rows.Scan(&key, &note); err != nil {
			fmt.Println("扫描失败:", err)
			os.Exit(2)
		}
		fmt.Printf("  %s → %s\n", key, note)
	}
	fmt.Println("  同一业务两行 = 需要业务层合并；这就是 AP 的账单。")
	fmt.Println("可退：B225_DRYRUN=1 重跑 demo，不写任何行；回滚 SQL 见 README（不自动删数据）。")
}
