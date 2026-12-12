// 37.3 生产版：真实 MySQL 8.0.46 上的分区裁剪 + 两库路由 + 双写/回退。
// 用法见同目录 README.md；所有 SQL 都在本机容器真实执行。
package main

import (
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	_ "github.com/go-sql-driver/mysql"
)

type Config struct {
	LegacyDSN string `json:"legacy_dsn"`
	NewDSN    string `json:"new_dsn"`
	Shards    int    `json:"shards"`
}

func die(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "FATAL:", err)
		os.Exit(1)
	}
}

func version(db *sql.DB) string {
	var v string
	die(db.QueryRow("SELECT VERSION()").Scan(&v))
	return v
}

func exec(db *sql.DB, sqlText string, args ...any) {
	_, err := db.Exec(sqlText, args...)
	die(err)
}

// 分区裁剪：MySQL 8 的 EXPLAIN 结果里有 partitions 列，列出真正扫的分区。
func explainPartitions(db *sql.DB, where string) string {
	rows, err := db.Query("EXPLAIN SELECT * FROM orders_part WHERE " + where)
	die(err)
	defer rows.Close()
	cols, err := rows.Columns()
	die(err)
	idx := -1
	for i, c := range cols {
		if c == "partitions" {
			idx = i
		}
	}
	if idx < 0 {
		die(fmt.Errorf("EXPLAIN 没有 partitions 列: %v", cols))
	}
	var out []string
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		die(rows.Scan(ptrs...))
		if b, ok := vals[idx].([]byte); ok {
			out = append(out, string(b))
		} else {
			out = append(out, fmt.Sprint(vals[idx]))
		}
	}
	return strings.Join(out, ",")
}

func count(db *sql.DB) int {
	var n int
	die(db.QueryRow("SELECT COUNT(*) FROM orders").Scan(&n))
	return n
}

func main() {
	cfgPath := flag.String("config", "routes.json", "配置文件")
	simulateFail := flag.Bool("simulate-new-write-fail", false, "模拟新片写失败（用错密码连新片）")
	dualWrite := flag.Bool("dual-write", true, "双写开关；false = 已回退")
	readNew := flag.Int("read-new-percent", 0, "切到新片的读比例：0 = 已回退，100 = 全切")
	cutover := flag.Bool("cutover", false, "校验不一致时拒绝切流（退出码 2）")
	flag.Parse()

	raw, err := os.ReadFile(*cfgPath)
	die(err)
	var cfg Config
	die(json.Unmarshal(raw, &cfg))
	if cfg.Shards < 2 {
		die(fmt.Errorf("shards 至少 2，实为 %d", cfg.Shards))
	}

	legacy, err := sql.Open("mysql", cfg.LegacyDSN)
	die(err)
	defer legacy.Close()
	newDB, err := sql.Open("mysql", cfg.NewDSN)
	die(err)
	defer newDB.Close()
	die(legacy.Ping())
	die(newDB.Ping())
	fmt.Printf("【连】两库均连上，MySQL 版本 legacy=%s / new=%s\n", version(legacy), version(newDB))

	// 1. MySQL 原生分区：同一张表、同一个库，切成 4 个物理段。
	exec(legacy, "DROP TABLE IF EXISTS orders_part")
	exec(legacy, `CREATE TABLE orders_part (
		id BIGINT NOT NULL, user_id INT NOT NULL, amount INT NOT NULL,
		PRIMARY KEY (id, user_id)
	) ENGINE=InnoDB PARTITION BY HASH(user_id) PARTITIONS 4`)
	for i := 1; i <= 4; i++ {
		exec(legacy, "INSERT INTO orders_part (id, user_id, amount) VALUES (?, ?, ?)", i, i, i*10)
	}
	fmt.Println("\n【分区】同一库内 PARTITION BY HASH(user_id) PARTITIONS 4，EXPLAIN 看扫了哪几段：")
	fmt.Printf("  WHERE user_id=1        → 分区 %s\n", explainPartitions(legacy, "user_id=1"))
	fmt.Printf("  WHERE user_id IN (1,2) → 分区 %s\n", explainPartitions(legacy, "user_id IN (1,2)"))
	var parts int
	die(legacy.QueryRow(`SELECT COUNT(*) FROM information_schema.PARTITIONS
		WHERE TABLE_SCHEMA='legacy' AND TABLE_NAME='orders_part'`).Scan(&parts))
	fmt.Printf("  物理段数量：%d（SQL 仍打到一个库，事务/JOIN/唯一索引都在库内）\n", parts)

	// 2. 分片：两条真实连接、两个库，按 user_id % 2 路由。
	for _, db := range []*sql.DB{legacy, newDB} {
		exec(db, "DROP TABLE IF EXISTS orders")
		exec(db, `CREATE TABLE orders (
			id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
			user_id INT NOT NULL, amount INT NOT NULL, note VARCHAR(64) NOT NULL
		) ENGINE=InnoDB`)
		exec(db, "DROP TABLE IF EXISTS orders_auto")
		exec(db, `CREATE TABLE orders_auto (
			id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY, user_id INT NOT NULL
		) ENGINE=InnoDB`)
	}
	fmt.Println("\n【分片】user_id % 2 路由到两个库（本机用两个 schema 代替两台实例，连接与 SQL 都是真的）：")
	for uid := 1; uid <= 4; uid++ {
		db, name := legacy, "legacy(A)"
		if uid%cfg.Shards == 1 {
			db, name = newDB, "newshard(B)"
		}
		exec(db, "INSERT INTO orders (user_id, amount, note) VALUES (?, ?, ?)", uid, uid*100, "route-demo")
		fmt.Printf("  user_id=%d → %s\n", uid, name)
	}
	fmt.Printf("  查全部订单：legacy=%d 条 + newshard=%d 条，应用层归并得 %d 条（不带分片键就扇出）\n",
		count(legacy), count(newDB), count(legacy)+count(newDB))

	// 3. 失败路径一：两片各自 AUTO_INCREMENT，全局主键撞号。
	exec(legacy, "INSERT INTO orders_auto (user_id) VALUES (1)")
	exec(newDB, "INSERT INTO orders_auto (user_id) VALUES (1)")
	var idA, idB int64
	die(legacy.QueryRow("SELECT MAX(id) FROM orders_auto").Scan(&idA))
	die(newDB.QueryRow("SELECT MAX(id) FROM orders_auto").Scan(&idB))
	fmt.Printf("\n【失败1】两片各自自增：legacy 新 id=%d，newshard 新 id=%d → 全局撞号 %v\n", idA, idB, idA == idB)

	// 4. 失败路径二：新片写失败，老片照常提交，切流必须停下。
	badDSN := "root:wrong-password@tcp(127.0.0.1:13393)/newshard"
	if *simulateFail {
		bad, err := sql.Open("mysql", badDSN)
		die(err)
		defer bad.Close()
		fmt.Println("\n【失败2】新片 DSN 故意写错密码，模拟双写时新片写失败：")
		_, err = bad.Exec("INSERT INTO orders (user_id, amount, note) VALUES (?, ?, ?)", 99, 9900, "dual-write")
		fmt.Printf("  新片写返回：%v\n", err)
		exec(legacy, "INSERT INTO orders (user_id, amount, note) VALUES (?, ?, ?)", 99, 9900, "dual-write")
		fmt.Printf("  老片照常提交，当前 legacy=%d 条 / newshard=%d 条；差异 %d 条\n",
			count(legacy), count(newDB), count(legacy)-count(newDB))
	} else {
		fmt.Println("\n【失败2】未开启（加 -simulate-new-write-fail 重跑，会用错误密码真实写失败）")
	}

	// 5. 校验与可退：差异超阈值就拒绝切流；开关全关等于回到单片老库。
	diff := count(legacy) - count(newDB)
	fmt.Printf("\n【校验】切流前对比两片行数，差异=%d 条\n", diff)
	if *cutover && diff != 0 {
		fmt.Println("  校验不通过：拒绝切流，读仍 100% 走 legacy（可退）")
		if diff > 0 {
			os.Exit(2)
		}
	}
	fmt.Printf("【回退】dual_write=%v / read_new_percent=%d%% → 当前读路由：%d%% legacy / %d%% newshard\n",
		*dualWrite, *readNew, 100-*readNew, *readNew)
}
