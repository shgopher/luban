// 生产版：MySQL 8.0.46 存三个 acceptor 在每个 slot 上的 promised / accepted 状态。
// 演示稳态 leader 跳过阶段 1、换 leader 后先 prepare 继承、跳过阶段 1 覆盖已选定值、
// 陈旧编号被拒、dry-run 可退。DSN 由 MP214_DSN 注入，口令不入库。
package main

import (
	"database/sql"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	_ "github.com/go-sql-driver/mysql"
)

const slots = 4

var acceptors = []string{"A1", "A2", "A3"}

type vote struct {
	promised, an int
	av           string
}

func openDB() *sql.DB {
	dsn := os.Getenv("MP214_DSN")
	if dsn == "" {
		fmt.Println("FATAL: MP214_DSN 未设置（DSN 由环境变量注入，口令不入库）")
		os.Exit(2)
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		fmt.Printf("FATAL: sql.Open: %v\n", err)
		os.Exit(2)
	}
	if err := db.Ping(); err != nil {
		fmt.Printf("FATAL: db.Ping: %v\n", err)
		os.Exit(2)
	}
	return db
}

// upsert 只写自己的表；用 UPSERT 而不是 DELETE，reset 不删除任何既有行。
func upsert(db *sql.DB, who string, slot, promised, an int, av string) error {
	_, err := db.Exec(`INSERT INTO mp214_acceptors(a,slot,promised,an,av) VALUES(?,?,?,?,?)
		ON DUPLICATE KEY UPDATE promised=VALUES(promised), an=VALUES(an), av=VALUES(av)`,
		who, slot, promised, an, av)
	return err
}

func load(db *sql.DB, slot int) (map[string]vote, error) {
	rows, err := db.Query(`SELECT a,promised,an,av FROM mp214_acceptors WHERE slot=? ORDER BY a`, slot)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]vote{}
	for rows.Next() {
		var who string
		var v vote
		if err := rows.Scan(&who, &v.promised, &v.an, &v.av); err != nil {
			return nil, err
		}
		out[who] = v
	}
	return out, rows.Err()
}

func chosen(db *sql.DB, slot int) (string, error) {
	vs, err := load(db, slot)
	if err != nil {
		return "", err
	}
	cnt := map[string]int{}
	for _, v := range vs {
		if v.an > 0 {
			cnt[v.av]++
		}
	}
	keys := make([]string, 0, len(cnt))
	for k := range cnt {
		if cnt[k] >= 2 {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	if len(keys) == 0 {
		return "", nil
	}
	return keys[0], nil
}

func mustInt(s string) int {
	v, err := strconv.Atoi(s)
	if err != nil {
		fmt.Printf("FATAL: 参数不是整数 %q: %v\n", s, err)
		os.Exit(2)
	}
	return v
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("用法: mp214 <setup|steady|skip|recover|write|stale|show> [参数]")
		os.Exit(64)
	}
	db := openDB()
	defer db.Close()
	cmd := os.Args[1]

	switch cmd {
	case "setup":
		for slot := 1; slot <= slots; slot++ {
			for _, who := range acceptors {
				if err := upsert(db, who, slot, 0, 0, ""); err != nil {
					fmt.Printf("FATAL: setup: %v\n", err)
					os.Exit(2)
				}
			}
		}
		fmt.Printf("setup OK: 3 acceptor x %d slot 全部 promised=0 accepted=0（UPSERT，不删除任何行）\n", slots)

	case "steady":
		for i, v := range []string{"a", "b", "c"} {
			slot, n := i+1, i+1
			for _, who := range acceptors[:2] { // A3 掉线
				if err := upsert(db, who, slot, n, n, v); err != nil {
					fmt.Printf("FATAL: steady: %v\n", err)
					os.Exit(2)
				}
			}
			fmt.Printf("L1 accept(slot%d,n=%d,%q) → A1、A2 接受，A3 掉线\n", slot, n, v)
		}
		parts := make([]string, 3)
		for i := range parts {
			v, _ := chosen(db, i+1)
			parts[i] = fmt.Sprintf("%q", v)
		}
		fmt.Printf("chosen=[%s %s %s]：slot3 已选定为 \"c\"，L1 还没学习就崩了\n", parts[0], parts[1], parts[2])

	case "skip":
		if err := upsert(db, "A1", 3, 10, 10, "X"); err != nil {
			fmt.Printf("FATAL: skip: %v\n", err)
			os.Exit(2)
		}
		for _, who := range acceptors[1:] {
			if err := upsert(db, who, 3, 10, 10, "X"); err != nil {
				fmt.Printf("FATAL: skip: %v\n", err)
				os.Exit(2)
			}
		}
		v, _ := chosen(db, 3)
		fmt.Printf("错误做法：L2 跳过阶段 1，accept(slot3,n=10,\"X\") → chosen[slot3]=%q\n", v)

	case "recover":
		tx, err := db.Begin()
		if err != nil {
			fmt.Printf("FATAL: begin: %v\n", err)
			os.Exit(2)
		}
		rows, err := tx.Query(`SELECT a,promised,an,av FROM mp214_acceptors WHERE slot=3 ORDER BY a FOR UPDATE`)
		if err != nil {
			fmt.Printf("FATAL: prepare query: %v\n", err)
			os.Exit(2)
		}
		bestN, bestV, promised := 0, "", 0
		for rows.Next() {
			var who string
			var v vote
			if err := rows.Scan(&who, &v.promised, &v.an, &v.av); err != nil {
				fmt.Printf("FATAL: scan: %v\n", err)
				os.Exit(2)
			}
			promised++
			if v.an > bestN {
				bestN, bestV = v.an, v.av
			}
		}
		rows.Close()
		if _, err := tx.Exec(`UPDATE mp214_acceptors SET promised=10 WHERE slot=3`); err != nil {
			fmt.Printf("FATAL: prepare promise: %v\n", err)
			os.Exit(2)
		}
		if err := tx.Commit(); err != nil {
			fmt.Printf("FATAL: commit: %v\n", err)
			os.Exit(2)
		}
		fmt.Printf("phase1(slot3,n=10)：多数派承诺=%d，学到最高编号 (n=%d,v=%q)\n", promised, bestN, bestV)
		for _, who := range acceptors {
			if err := upsert(db, who, 3, 10, 10, bestV); err != nil {
				fmt.Printf("FATAL: accept: %v\n", err)
				os.Exit(2)
			}
		}
		v, _ := chosen(db, 3)
		fmt.Printf("正确做法：accept(slot3,n=10,%q) → chosen[slot3]=%q\n", bestV, v)

	case "write", "stale":
		// write <slot> <value> <ballot> [dry]；stale 固定用编号 9 打 slot4。
		slot, value, ballot, dry := 4, "X", 9, false
		if cmd == "write" {
			if len(os.Args) < 5 {
				fmt.Println("用法: mp214 write <slot> <value> <ballot> [dry]")
				os.Exit(64)
			}
			slot, value, ballot = mustInt(os.Args[2]), os.Args[3], mustInt(os.Args[4])
			dry = len(os.Args) >= 6 && os.Args[5] == "dry"
		}
		vs, err := load(db, slot)
		if err != nil {
			fmt.Printf("FATAL: load: %v\n", err)
			os.Exit(2)
		}
		for _, who := range acceptors {
			if v, ok := vs[who]; ok && v.promised >= ballot {
				fmt.Printf("REJECT: %s 在 slot%d 已承诺 n=%d，拒绝陈旧编号 n=%d\n", who, slot, v.promised, ballot)
				fmt.Printf("write slot=%d value=%q ballot=%d → 0 张接受，未达多数派（rc=3）\n", slot, value, ballot)
				os.Exit(3)
			}
		}
		if dry {
			fmt.Printf("dry-run：计划 accept(slot%d,n=%d,%q) → 多数派 2/3；未写库（可退，rc=0）\n", slot, ballot, value)
			os.Exit(0)
		}
		for _, who := range acceptors[:2] { // 稳态 leader 只找多数派
			if err := upsert(db, who, slot, ballot, ballot, value); err != nil {
				fmt.Printf("FATAL: accept: %v\n", err)
				os.Exit(2)
			}
		}
		v, _ := chosen(db, slot)
		fmt.Printf("write slot=%d value=%q ballot=%d → A1、A2 接受，chosen=%q（rc=0）\n", slot, value, ballot, v)

	case "show":
		for slot := 1; slot <= slots; slot++ {
			vs, err := load(db, slot)
			if err != nil {
				fmt.Printf("FATAL: show: %v\n", err)
				os.Exit(2)
			}
			parts := make([]string, 0, 3)
			for _, who := range acceptors {
				v := vs[who]
				parts = append(parts, fmt.Sprintf("%s(p=%d,n=%d,v=%q)", who, v.promised, v.an, v.av))
			}
			v, _ := chosen(db, slot)
			fmt.Printf("slot%d chosen=%q | %s\n", slot, v, strings.Join(parts, " "))
		}

	default:
		fmt.Printf("未知命令 %q\n", cmd)
		os.Exit(64)
	}
}
