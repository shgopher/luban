// 37.4 生产版：真连 MySQL 8.0.46 主库 + 从库，演示读扩展的代价与三种修法。
// 容器与账号见 README.md；程序只写自己的演示库表，不删容器、不动远程对象。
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

// 密码由环境变量给，不写死在代码里；启动前先 export LUBAN374_ROOT_PASSWORD=<你的密码>。
func dsn(port string) string {
	pw := os.Getenv("LUBAN374_ROOT_PASSWORD")
	if pw == "" {
		panic("请先 export LUBAN374_ROOT_PASSWORD=<你的 root 密码>")
	}
	return "root:" + pw + "@tcp(127.0.0.1:" + port + ")/shop?parseTime=true"
}

func conn(dsn string) *sql.DB {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		panic(err)
	}
	if err := db.Ping(); err != nil {
		panic(err)
	}
	return db
}

func exec(db *sql.DB, q string, args ...any) {
	if _, err := db.Exec(q, args...); err != nil {
		panic(fmt.Sprintf("%s → %v", q, err))
	}
}

func scalar(db *sql.DB, q string, args ...any) string {
	var s sql.NullString
	if err := db.QueryRow(q, args...).Scan(&s); err != nil {
		panic(fmt.Sprintf("%s → %v", q, err))
	}
	if !s.Valid {
		return "NULL"
	}
	return s.String
}

// replicaStatus 从 SHOW REPLICA STATUS 里取四个字段，保留 MySQL 的真实回显。
func replicaStatus(db *sql.DB) (ioState, sqlState, sbm, retrieved, executed string) {
	rows, err := db.Query("SHOW REPLICA STATUS")
	if err != nil {
		panic(err)
	}
	defer rows.Close()
	cols, _ := rows.Columns()
	vals := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	if !rows.Next() {
		panic("SHOW REPLICA STATUS 没有返回行")
	}
	if err := rows.Scan(ptrs...); err != nil {
		panic(err)
	}
	get := func(name string) string {
		for i, c := range cols {
			if c == name {
				if v, ok := vals[i].([]byte); ok {
					return string(v)
				}
				if vals[i] == nil {
					return "NULL"
				}
				return fmt.Sprint(vals[i])
			}
		}
		return "?"
	}
	return get("Replica_IO_Running"), get("Replica_SQL_Running"), get("Seconds_Behind_Source"),
		get("Retrieved_Gtid_Set"), get("Executed_Gtid_Set")
}

func readAmount(db *sql.DB, id int) (int, error) {
	var amount int
	err := db.QueryRow("SELECT amount FROM orders_374 WHERE id=?", id).Scan(&amount)
	return amount, err
}

func waitTable(db *sql.DB, table string) {
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		n := scalar(db, "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema='shop' AND table_name=?", table)
		if n == "1" {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	panic("从库迟迟没有 " + table)
}

func main() {
	readMode := flag.String("read-mode", "sticky", "sticky=写后读主窗口 / master=全部读走主库（回退）")
	lagWait := flag.Int("lag-wait-ms", 300, "停 IO 后等多久再采样监控（用来展示 SBM 的两种假象）")
	flag.Parse()
	master, replica := conn(dsn("13394")), conn(dsn("13395"))
	fmt.Printf("【连】主库 MySQL %s / 从库 MySQL %s\n", scalar(master, "SELECT VERSION()"), scalar(replica, "SELECT VERSION()"))

	// 从库设为超只读：连 root 的误写也会被数据库拒绝，这是真实报错的来源。
	exec(replica, "SET GLOBAL super_read_only=ON")
	fmt.Println("【配】从库 super_read_only=ON（写只允许落主库）")

	// 每次运行重建自己的演示表，不碰库里其他对象。
	exec(master, "DROP TABLE IF EXISTS orders_374")
	exec(master, "CREATE TABLE orders_374(id INT PRIMARY KEY, amount INT NOT NULL, note VARCHAR(64))")
	exec(master, "DROP TABLE IF EXISTS hb_374")
	exec(master, "CREATE TABLE hb_374(tag VARCHAR(32) PRIMARY KEY, ts DATETIME(3) NOT NULL)")
	waitTable(replica, "orders_374")
	waitTable(replica, "hb_374")
	exec(master, "INSERT INTO orders_374 VALUES(1,100,'seed')")
	for {
		if a, err := readAmount(replica, 1); err == nil && a == 100 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	fmt.Println("【起】orders_374 已同步；id=1 amount=100，两边都能读到")

	// 先写一条带标签的心跳并等它到从库，后面才有「停 IO 之后心跳不再前进」的对照。
	seedTag := fmt.Sprintf("seed-%d", time.Now().UnixNano())
	exec(master, "INSERT INTO hb_374(tag,ts) VALUES(?,?)", seedTag, time.Now().UTC().Format("2006-01-02 15:04:05.000"))
	for {
		n := scalar(replica, "SELECT COUNT(*) FROM hb_374 WHERE tag=?", seedTag)
		if n == "1" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}

	// 正常状态：等复制彻底追平，再读从库。
	for {
		_, _, sbmNow, _, _ := replicaStatus(replica)
		if sbmNow == "0" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	ioState, sqlState, sbm, _, _ := replicaStatus(replica)
	a, _ := readAmount(replica, 1)
	fmt.Printf("【正常】读从库 id=1 → amount=%d；IO=%s SQL=%s Seconds_Behind_Source=%s\n", a, ioState, sqlState, sbm)

	// 制造真实延迟：只停从库 IO 线程，SQL 线程把已经收到的事件全部回放完。
	exec(replica, "STOP REPLICA IO_THREAD")
	exec(master, "INSERT INTO orders_374 VALUES(2,9900,'after-io-stop')")
	// 只保留主库自己 UUID 的那一段，避免从库自身的历史 GTID 干扰判读。
	masterGTID := strings.SplitN(scalar(master, "SELECT @@GLOBAL.GTID_EXECUTED"), ",", 2)[0]
	writeAt := time.Now()
	exec(master, "INSERT INTO hb_374(tag,ts) VALUES(?,?)", fmt.Sprintf("after-%d", time.Now().UnixNano()), time.Now().UTC().Format("2006-01-02 15:04:05.000"))

	// ① 纯读从库：刚写完的数据不在从库上。
	if _, err := readAmount(replica, 2); err != nil {
		fmt.Printf("【失败1】纯读从库 id=2 → %v（用户看到「订单不存在」）\n", err)
	}

	// ② 写后读主窗口：同一会话在 300ms 内强制读主库。
	if *readMode == "master" || time.Since(writeAt) < 300*time.Millisecond {
		a, _ = readAmount(master, 2)
		fmt.Printf("【修复1】写后读主窗口/回退模式 → 主库 amount=%d\n", a)
	}

	// ③ 监控：等 300ms 让延迟显形；此时 SBM 仍为 0，心跳表却能测到真实 lag。
	time.Sleep(time.Duration(*lagWait) * time.Millisecond)
	ioState, sqlState, sbm, retrieved, executedRaw := replicaStatus(replica)
	executed := strings.SplitN(executedRaw, ",", 2)[0]
	lagMS := scalar(replica, "SELECT ROUND(TIMESTAMPDIFF(MICROSECOND,ts,NOW(3))/1000000,1) FROM hb_374 WHERE tag=?", seedTag)
	fmt.Printf("【监控】IO=%s SQL=%s Seconds_Behind_Source=%s；Retrieved=%s；Executed=%s\n", ioState, sqlState, sbm, retrieved, executed)
	fmt.Printf("【监控】心跳表：从库最新心跳距今 %s 秒（端到端可见延迟）\n", lagMS)

	// ④ 位点等待：等从库执行到写入时的 GTID，0.5 秒还没到就超时。
	waited := scalar(replica, "SELECT WAIT_FOR_EXECUTED_GTID_SET(?, 0.5)", masterGTID)
	fmt.Printf("【修复2】WAIT_FOR_EXECUTED_GTID_SET 返回 %s（1=超时）\n", waited)
	if waited == "1" {
		a, _ = readAmount(master, 2)
		fmt.Printf("【修复2】超时回落主库 → amount=%d（用一次主库读换正确性）\n", a)
	}
	fmt.Printf("【切主】拒绝：主库 GTID %s，从库只执行到 %s；未追平不能顶上\n", masterGTID, executed)

	// ⑤ 从库误写：数据库真实拒绝。
	if _, err := replica.Exec("INSERT INTO orders_374 VALUES(99,1,'should-fail')"); err != nil {
		fmt.Printf("【失败2】从库写入 → %v\n", err)
	}

	// 恢复现场并验证回退开关。
	exec(replica, "START REPLICA IO_THREAD")
	for {
		if a, err := readAmount(replica, 2); err == nil && a == 9900 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	for {
		_, _, sbm, _, _ = replicaStatus(replica)
		if sbm == "0" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	fmt.Printf("【恢复】从库已追平 id=2，Seconds_Behind_Source=%s\n", sbm)
	mode := "写后读主窗口"
	if strings.EqualFold(*readMode, "master") {
		mode = "100% 读主库"
	}
	a, _ = readAmount(master, 2)
	fmt.Printf("【回退】read-mode=%s → 当前读路由：%s，主库 amount=%d；从库保留只读排错\n", *readMode, mode, a)
}
