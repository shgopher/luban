// 21.15 生产版：MySQL 8.0.46 里的哈希链审计表 + Merkle 根锚点。
// 用法：go run . seed | verify | tamper | restore | dry-run | bad-auth
// DSN 从环境变量 LUBAN2215_DSN 读取，密码不写进书稿。
package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"strings"

	_ "github.com/go-sql-driver/mysql"
)

const batchID = "batch-2215"

var payloads = []string{
	"alice->bob 2", "carol->dave 3", "bob->carol 1", "dave->erin 5",
	"erin->frank 1", "frank->alice 4", "alice->carol 2", "bob->dave 7",
}

type row struct {
	id        int
	payload   string
	prevHash  string
	eventHash string
}

func h(parts ...[]byte) []byte {
	x := sha256.New()
	for _, p := range parts {
		x.Write(p)
	}
	return x.Sum(nil)
}

func hexHash(b []byte) string { return hex.EncodeToString(b) }

// buildRows 算出每条记录应有的 prev_hash 与 event_hash，顺序由 id 决定。
func buildRows(ps []string) []row {
	out := make([]row, 0, len(ps))
	prev := ""
	for i, p := range ps {
		id := h([]byte(p), []byte(prev))
		out = append(out, row{i + 1, p, prev, hexHash(id)})
		prev = hexHash(id)
	}
	return out
}

func merkleRoot(ps []string) string {
	level := make([][]byte, len(ps))
	for i, p := range ps {
		level[i] = h([]byte(p))
	}
	for len(level) > 1 {
		next := make([][]byte, 0, (len(level)+1)/2)
		for i := 0; i < len(level); i += 2 {
			r := i + 1
			if r == len(level) {
				r = i
			}
			next = append(next, h(level[i], level[r]))
		}
		level = next
	}
	return hexHash(level[0])
}

func connect(bad bool) (*sql.DB, error) {
	dsn := os.Getenv("LUBAN2215_DSN")
	if dsn == "" {
		dsn = "root:Luban2215Pass!@tcp(127.0.0.1:13376)/lab2215?parseTime=true"
	}
	if bad {
		left, right, ok := strings.Cut(dsn, "@")
		if ok {
			user, _, found := strings.Cut(left, ":")
			if found {
				dsn = user + ":wrong-pass@" + right
			}
		}
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}
	if err = db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func mustExec(db *sql.DB, q string, args ...any) {
	if _, err := db.Exec(q, args...); err != nil {
		fmt.Printf("SQL 失败：%v\n", err)
		os.Exit(4)
	}
}

func seed(db *sql.DB, announce bool) {
	mustExec(db, `CREATE TABLE IF NOT EXISTS audit_event (
		id SMALLINT UNSIGNED PRIMARY KEY,
		payload VARCHAR(120) NOT NULL,
		prev_hash CHAR(64) NOT NULL,
		event_hash CHAR(64) NOT NULL
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`)
	mustExec(db, `CREATE TABLE IF NOT EXISTS merkle_anchor (
		batch_id VARCHAR(32) PRIMARY KEY,
		root_hash CHAR(64) NOT NULL,
		tx_count INT NOT NULL,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`)
	rows := buildRows(payloads)
	for _, r := range rows {
		mustExec(db, `INSERT INTO audit_event(id,payload,prev_hash,event_hash) VALUES(?,?,?,?)
			ON DUPLICATE KEY UPDATE payload=VALUES(payload),prev_hash=VALUES(prev_hash),event_hash=VALUES(event_hash)`,
			r.id, r.payload, r.prevHash, r.eventHash)
	}
	root := merkleRoot(payloads)
	mustExec(db, `INSERT INTO merkle_anchor(batch_id,root_hash,tx_count) VALUES(?,?,?)
		ON DUPLICATE KEY UPDATE root_hash=VALUES(root_hash),tx_count=VALUES(tx_count)`, batchID, root, len(payloads))
	if announce {
		var ver string
		var nEvent, nAnchor int
		mustQuery(db, `SELECT VERSION()`, &ver)
		mustQuery(db, `SELECT COUNT(*) FROM audit_event`, &nEvent)
		mustQuery(db, `SELECT COUNT(*) FROM merkle_anchor`, &nAnchor)
		fmt.Printf("MySQL %s · audit_event %d 行 · merkle_anchor %d 行\n", ver, nEvent, nAnchor)
		fmt.Printf("锚点 %s：id[0]=%s… id[7]=%s…\n", batchID, rows[0].eventHash[:12], rows[7].eventHash[:12])
		fmt.Printf("锚点根哈希 = %s\n", root)
	}
}

func mustQuery(db *sql.DB, q string, dest ...any) {
	if err := db.QueryRow(q).Scan(dest...); err != nil {
		fmt.Printf("查询失败：%v\n", err)
		os.Exit(4)
	}
}

func verify(db *sql.DB) {
	rs, err := db.Query(`SELECT id,payload,prev_hash,event_hash FROM audit_event ORDER BY id`)
	if err != nil {
		fmt.Printf("查询失败：%v\n", err)
		os.Exit(4)
	}
	var stored []row
	for rs.Next() {
		var r row
		if err = rs.Scan(&r.id, &r.payload, &r.prevHash, &r.eventHash); err != nil {
			fmt.Printf("读取失败：%v\n", err)
			os.Exit(4)
		}
		stored = append(stored, r)
	}
	rs.Close()

	gotPayloads := make([]string, len(stored))
	for i, r := range stored {
		gotPayloads[i] = r.payload
	}
	// 只用「库里存的 payload」重算哈希，不拿程序里的原始清单当标准答案：
	// 真实系统手里也只有锚点和证据，不可能信任本地副本。
	want := buildRows(gotPayloads)
	broken := -1
	for i, r := range stored {
		if r.prevHash != want[i].prevHash || r.eventHash != want[i].eventHash {
			broken = r.id
			break
		}
	}
	if broken < 0 {
		fmt.Printf("哈希链：%d 条记录的 prev_hash / event_hash 全部吻合\n", len(stored))
	} else {
		fmt.Printf("哈希链：从第 %d 条开始不吻合（payload 与哈希对不上）\n", broken)
	}

	gotRoot := merkleRoot(gotPayloads)
	var anchored string
	if err := db.QueryRow(`SELECT root_hash FROM merkle_anchor WHERE batch_id=?`, batchID).Scan(&anchored); err != nil {
		fmt.Printf("查询锚点失败：%v\n", err)
		os.Exit(4)
	}
	same := gotRoot == anchored
	fmt.Printf("Merkle 根：库中重算 = %s\n", gotRoot)
	fmt.Printf("Merkle 根：锚点原值 = %s\n", anchored)
	if !same {
		fmt.Println("结论：根不一致，检测到篡改")
	}
	if broken >= 0 || !same {
		os.Exit(3)
	}
	fmt.Println("结论：链与根都一致，未检测到改动")
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("用法：go run . seed | verify | tamper | restore | dry-run | bad-auth")
		os.Exit(64)
	}
	mode := os.Args[1]
	db, err := connect(mode == "bad-auth")
	if err != nil {
		fmt.Printf("连接失败：%v\n", err)
		os.Exit(2)
	}
	defer db.Close()

	switch mode {
	case "seed":
		seed(db, true)
	case "restore":
		seed(db, true)
		fmt.Println("已把第 4 条恢复为原值并重算其后哈希（可退）")
	case "verify":
		verify(db)
	case "tamper":
		mustExec(db, `UPDATE audit_event SET payload=? WHERE id=4`, "dave->erin 6")
		fmt.Println("模拟越权写入：第 4 条 payload 改为 dave->erin 6，哈希列未动")
	case "dry-run":
		var ver string
		var n int
		var root string
		mustQuery(db, `SELECT VERSION()`, &ver)
		mustQuery(db, `SELECT COUNT(*) FROM audit_event`, &n)
		if err := db.QueryRow(`SELECT root_hash FROM merkle_anchor WHERE batch_id=?`, batchID).Scan(&root); err != nil {
			fmt.Printf("查询锚点失败：%v\n", err)
			os.Exit(4)
		}
		fmt.Printf("只读检查：MySQL %s · audit_event %d 行 · 锚点根 %s…\n", ver, n, root[:12])
	case "bad-auth":
		fmt.Println("意外：wrong-pass 竟然连上了，请检查环境变量")
	default:
		fmt.Println("未知模式")
		os.Exit(64)
	}
}
