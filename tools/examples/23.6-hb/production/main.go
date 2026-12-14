package main

// 生产版：把 happened-before 的图搬进真实 MySQL 8.0.46。
// 事件表 + 边表存规则 1/2 连出的边，递归 CTE 算规则 3（传递闭包），
// 向量时钟表存每个事件的因果时间，Go 侧逐分量比较来验证并发判定。
// 与原理版用的是同一组 8 事件，因此关系矩阵、并发对数应逐字一致。

import (
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	_ "github.com/go-sql-driver/mysql"
)

const defaultDSN = "root:hb236Qa@tcp(127.0.0.1:13360)/lab236?parseTime=true"

var evOrder = []string{"e1", "e2", "e3", "f1", "f2", "f3", "g1", "g2"}

// 【规则 1】程序顺序边；【规则 2】消息边。与 principle/main.go 完全相同。
type edge struct{ src, dst, kind string }

var edges = []edge{
	{"e1", "e2", "程序顺序"}, {"e2", "e3", "程序顺序"},
	{"f1", "f2", "程序顺序"}, {"f2", "f3", "程序顺序"},
	{"g1", "g2", "程序顺序"},
	{"e2", "f2", "消息 e2→f2"}, {"f3", "g2", "消息 f3→g2"},
}

// 同一组事件的向量时钟：[P1, P2, P3]，按标准算法（发送携带、接收取 max 后自增）算出。
var clocks = map[string][3]int{
	"e1": {1, 0, 0}, "e2": {2, 0, 0}, "e3": {3, 0, 0},
	"f1": {0, 1, 0}, "f2": {2, 2, 0}, "f3": {2, 3, 0},
	"g1": {0, 0, 1}, "g2": {2, 3, 2},
}

func main() {
	dsn := flag.String("dsn", defaultDSN, "MySQL DSN")
	seed := flag.Bool("seed", false, "建表并写入本实验的事件/边/向量时钟（只写自己的 hb236_* 表）")
	dry := flag.Bool("dry-run", false, "不连库、不写库，打印可执行步骤后退出")
	dup := flag.Bool("dup-edge", false, "故意重复插入一条已存在消息边，演示 1062 真实报错")
	flag.Parse()

	if *dry {
		fmt.Println("DRY-RUN：不连库、不写库。")
		fmt.Println("1) CREATE TABLE IF NOT EXISTS hb236_event / hb236_edge / hb236_clock")
		fmt.Println("2) 清空并写入本实验自己的 hb236_* 表（8 事件、7 条边、8 个向量时钟）")
		fmt.Println("3) WITH RECURSIVE 求可达对 → 关系矩阵 + 并发对计数")
		fmt.Println("4) 逐分量比较向量时钟 → 验证 f1∥e3、e1→f3")
		fmt.Println("回退：本实验不删任何既有表；需要复位时只 TRUNCATE hb236_* 三张自有表。")
		return
	}

	db, err := sql.Open("mysql", *dsn)
	if err != nil {
		fmt.Println("ERR DSN 解析失败：", err)
		os.Exit(2)
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		fmt.Println("ERR 连不上因果库：", err)
		os.Exit(2)
	}

	if *seed {
		if err := seedAll(db); err != nil {
			fmt.Println("ERR 写入实验数据失败：", err)
			os.Exit(3)
		}
		fmt.Println("已建表并写入本实验自有数据：hb236_event=8 / hb236_edge=7 / hb236_clock=8")
		return
	}

	if *dup {
		if err := dupEdge(db); err != nil {
			fmt.Println("ERR 重复边被主键挡住：", err)
			os.Exit(3)
		}
		return
	}

	reach, err := queryReach(db)
	if err != nil {
		fmt.Println("ERR 递归 CTE 失败：", err)
		os.Exit(4)
	}
	printMatrix(reach)

	clocksDB, err := queryClocks(db)
	if err != nil {
		fmt.Println("ERR 读取向量时钟失败：", err)
		os.Exit(5)
	}
	fmt.Println("\n=== 向量时钟逐分量比较（落库后读回，不再用内存常量）===")
	fmt.Printf("%-4s %-4s %-12s %-12s %-8s\n", "a", "b", "V(a)", "V(b)", "判定")
	for _, p := range [][2]string{{"f1", "e3"}, {"e3", "f2"}, {"e1", "f3"}} {
		a, b := clocksDB[p[0]], clocksDB[p[1]]
		fmt.Printf("%-4s %-4s %-12s %-12s %-8s\n", p[0], p[1], vec(a), vec(b), compare(a, b))
	}
}

func seedAll(db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS hb236_event (
			id   VARCHAR(8) PRIMARY KEY,
			proc CHAR(2) NOT NULL,
			seq  INT NOT NULL
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS hb236_edge (
			src  VARCHAR(8) NOT NULL,
			dst  VARCHAR(8) NOT NULL,
			kind VARCHAR(32) NOT NULL,
			PRIMARY KEY (src, dst)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS hb236_clock (
			event_id VARCHAR(8) PRIMARY KEY,
			vc       JSON NOT NULL
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`TRUNCATE TABLE hb236_edge`,
		`TRUNCATE TABLE hb236_clock`,
		`TRUNCATE TABLE hb236_event`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			return err
		}
	}
	for _, id := range evOrder {
		proc := string(id[0])
		seq, _ := strconv.Atoi(string(id[1]))
		if _, err := db.Exec(`INSERT INTO hb236_event(id,proc,seq) VALUES(?,?,?)`, id, proc, seq); err != nil {
			return err
		}
	}
	for _, e := range edges {
		if _, err := db.Exec(`INSERT INTO hb236_edge(src,dst,kind) VALUES(?,?,?)`, e.src, e.dst, e.kind); err != nil {
			return err
		}
	}
	for _, id := range evOrder {
		b, _ := json.Marshal(clocks[id])
		if _, err := db.Exec(`INSERT INTO hb236_clock(event_id,vc) VALUES(?,?)`, id, string(b)); err != nil {
			return err
		}
	}
	return nil
}

func dupEdge(db *sql.DB) error {
	_, err := db.Exec(`INSERT INTO hb236_edge(src,dst,kind) VALUES(?,?,?)`, "e2", "f2", "重复消息边")
	return err
}

// 规则 3：传递闭包。递归 CTE 从每个事件出发沿边走，走到的是所有因果后继。
func queryReach(db *sql.DB) (map[string]map[string]bool, error) {
	rows, err := db.Query(`WITH RECURSIVE reach(start_id, node) AS (
		SELECT id, id FROM hb236_event
		UNION
		SELECT r.start_id, e.dst FROM reach r JOIN hb236_edge e ON e.src = r.node
	)
	SELECT start_id, node FROM reach ORDER BY start_id, node`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	reach := map[string]map[string]bool{}
	for _, id := range evOrder {
		reach[id] = map[string]bool{}
	}
	for rows.Next() {
		var from, to string
		if err := rows.Scan(&from, &to); err != nil {
			return nil, err
		}
		reach[from][to] = true
	}
	return reach, rows.Err()
}

func queryClocks(db *sql.DB) (map[string][3]int, error) {
	rows, err := db.Query(`SELECT event_id, vc FROM hb236_clock`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][3]int{}
	for rows.Next() {
		var id, raw string
		if err := rows.Scan(&id, &raw); err != nil {
			return nil, err
		}
		var v [3]int
		if err := json.Unmarshal([]byte(raw), &v); err != nil {
			return nil, err
		}
		out[id] = v
	}
	return out, rows.Err()
}

func printMatrix(reach map[string]map[string]bool) {
	fmt.Println("=== 由 MySQL 递归 CTE（传递闭包）算出的 happened-before 关系 ===")
	fmt.Printf("%4s", "")
	for _, e := range evOrder {
		fmt.Printf("%4s", e)
	}
	fmt.Println()
	for _, a := range evOrder {
		fmt.Printf("%4s", a)
		for _, b := range evOrder {
			switch {
			case a == b:
				fmt.Printf("%4s", "=")
			case reach[a][b]:
				fmt.Printf("%4s", "→")
			case reach[b][a]:
				fmt.Printf("%4s", "←")
			default:
				fmt.Printf("%4s", "∥")
			}
		}
		fmt.Println()
	}
	conc, total := 0, len(evOrder)*(len(evOrder)-1)/2
	for i := 0; i < len(evOrder); i++ {
		for j := i + 1; j < len(evOrder); j++ {
			a, b := evOrder[i], evOrder[j]
			if !reach[a][b] && !reach[b][a] {
				conc++
			}
		}
	}
	fmt.Printf("\n并发对：%d / %d（%.0f%%）\n", conc, total, 100*float64(conc)/float64(total))
}

func vec(v [3]int) string {
	s := make([]string, 3)
	for i, n := range v {
		s[i] = strconv.Itoa(n)
	}
	return "[" + strings.Join(s, ",") + "]"
}

// a → b 当且仅当 a 的每个分量 ≤ b 的对应分量，且至少有一个严格小于。
func compare(a, b [3]int) string {
	le, strict := true, false
	for i := 0; i < 3; i++ {
		if a[i] > b[i] {
			le = false
			break
		}
		if a[i] < b[i] {
			strict = true
		}
	}
	if le && strict {
		return "a → b"
	}
	le2, strict2 := true, false
	for i := 0; i < 3; i++ {
		if b[i] > a[i] {
			le2 = false
			break
		}
		if b[i] < a[i] {
			strict2 = true
		}
	}
	if le2 && strict2 {
		return "b → a"
	}
	return "并发 ∥"
}
