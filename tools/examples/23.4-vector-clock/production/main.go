// 生产版：多主复制下，用存在 MySQL 里的版本向量检测并发写冲突。
// 三个数据中心各写各的，写前把请求向量与库里向量比较：
//   - 请求 happens-before 库里 → 陈旧写，拒绝（409 stale）
//   - 库里 happens-before 请求 → 因果后继，接受覆盖
//   - 两者不可比 → 并发写冲突，拒绝并要求调用方合并（409 conflict）
//   - 相同 → 幂等，直接返回当前值
// DSN 由环境变量 VC_DSN 注入，口令不入库。
package main

import (
	"database/sql"
	"fmt"
	"os"
	"strconv"

	_ "github.com/go-sql-driver/mysql"
)

const n = 3

type doc struct {
	content string
	v       [n]int
}

// hb：a 每个分量 ≤ b，且至少一个严格小 → a 因果先于 b。
func hb(a, b [n]int) bool {
	strict := false
	for i := range a {
		if a[i] > b[i] {
			return false
		}
		if a[i] < b[i] {
			strict = true
		}
	}
	return strict
}

func concurrent(a, b [n]int) bool { return !hb(a, b) && !hb(b, a) }
func equal(a, b [n]int) bool {
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func openDB() *sql.DB {
	dsn := os.Getenv("VC_DSN")
	if dsn == "" {
		fmt.Println("FATAL: VC_DSN 未设置（DSN 由环境变量注入，口令不入库）")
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

func load(tx *sql.Tx, id string) (doc, error) {
	var d doc
	err := tx.QueryRow("SELECT content,v0,v1,v2 FROM vc234_doc WHERE id=? FOR UPDATE", id).
		Scan(&d.content, &d.v[0], &d.v[1], &d.v[2])
	return d, err
}

// checkAndWrite 返回 (结果码, 说明, 是否发生写)。
func checkAndWrite(tx *sql.Tx, id, newContent string, req [n]int, dryRun bool) (int, string, bool) {
	cur, err := load(tx, id)
	if err != nil {
		return 2, fmt.Sprintf("FATAL: 读库失败: %v", err), false
	}
	fmt.Printf("  库内 v=%v 请求 v=%v\n", cur.v, req)
	switch {
	case equal(cur.v, req):
		return 0, "幂等：向量相同，不重写", false
	case hb(req, cur.v):
		return 3, "拒绝：stale 写（请求因果先于库内值）", false
	case hb(cur.v, req):
		if dryRun {
			return 0, "演练：因果后继，dry-run 不落库", false
		}
		if _, err := tx.Exec("UPDATE vc234_doc SET content=?,v0=?,v1=?,v2=? WHERE id=?",
			newContent, req[0], req[1], req[2], id); err != nil {
			return 2, fmt.Sprintf("FATAL: 写库失败: %v", err), false
		}
		return 0, "接受：因果后继，已覆盖", true
	default:
		return 4, "拒绝：并发写冲突（向量不可比），请合并后重试", false
	}
}

func mustAtoi(s string) int {
	v, err := strconv.Atoi(s)
	if err != nil {
		fmt.Printf("FATAL: 参数不是整数 %q: %v\n", s, err)
		os.Exit(2)
	}
	return v
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("用法: vc <reset|write|show> ...")
		os.Exit(64)
	}
	db := openDB()
	defer db.Close()
	cmd := os.Args[1]
	const id = "cart:sku1"

	switch cmd {
	case "reset":
		tx, err := db.Begin()
		if err != nil {
			fmt.Printf("FATAL: %v\n", err)
			os.Exit(2)
		}
		if _, err := tx.Exec("DELETE FROM vc234_doc WHERE id=?", id); err != nil {
			fmt.Printf("FATAL: %v\n", err)
			os.Exit(2)
		}
		if _, err := tx.Exec("INSERT INTO vc234_doc(id,content,v0,v1,v2) VALUES(?,'{}',0,0,0)", id); err != nil {
			fmt.Printf("FATAL: %v\n", err)
			os.Exit(2)
		}
		tx.Commit()
		fmt.Printf("reset OK: %s -> content={} v=[0 0 0]\n", id)

	case "write":
		// vc write <content> <v0> <v1> <v2> [dry]
		if len(os.Args) < 6 {
			fmt.Println("用法: vc write <content> <v0> <v1> <v2> [dry]")
			os.Exit(64)
		}
		content := os.Args[2]
		req := [n]int{mustAtoi(os.Args[3]), mustAtoi(os.Args[4]), mustAtoi(os.Args[5])}
		dry := len(os.Args) >= 7 && os.Args[6] == "dry"
		fmt.Printf("write content=%q dry=%v\n", content, dry)
		tx, err := db.Begin()
		if err != nil {
			fmt.Printf("FATAL: %v\n", err)
			os.Exit(2)
		}
		code, msg, wrote := checkAndWrite(tx, id, content, req, dry)
		if wrote {
			tx.Commit()
		} else {
			tx.Rollback()
		}
		fmt.Printf("  => %s (rc=%d)\n", msg, code)
		os.Exit(code)

	case "show":
		var d doc
		err := db.QueryRow("SELECT content,v0,v1,v2 FROM vc234_doc WHERE id=?", id).
			Scan(&d.content, &d.v[0], &d.v[1], &d.v[2])
		if err != nil {
			fmt.Printf("FATAL: %v\n", err)
			os.Exit(2)
		}
		fmt.Printf("show: %s content=%q v=%v\n", id, d.content, d.v)

	default:
		fmt.Printf("未知命令 %q\n", cmd)
		os.Exit(64)
	}
}
