// 生产版：事件只追加到 SQLite，状态靠“快照 + 尾部回放”算出来。
// 版本钉死：SQLite 引擎由下面的 SELECT sqlite_version() 打印；驱动 modernc.org/sqlite v1.34.5。
package main

import (
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	_ "modernc.org/sqlite"
)

const driverVersion = "modernc.org/sqlite v1.34.5"

type payload struct {
	Delta int `json:"delta"`
}

type state struct {
	Balance int `json:"balance"`
}

func openDB(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	_, err = db.Exec("PRAGMA busy_timeout=3000")
	return db, err
}

func initDB(db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS events (
			stream_id TEXT NOT NULL, seq INTEGER NOT NULL,
			type TEXT NOT NULL, payload TEXT NOT NULL,
			PRIMARY KEY (stream_id, seq))`,
		`CREATE TABLE IF NOT EXISTS snapshots (
			stream_id TEXT NOT NULL, seq INTEGER NOT NULL,
			state_json TEXT NOT NULL, driver TEXT NOT NULL,
			PRIMARY KEY (stream_id, seq))`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			return err
		}
	}
	var v string
	if err := db.QueryRow("SELECT sqlite_version()").Scan(&v); err != nil {
		return err
	}
	fmt.Printf("SQLite 引擎版本=%s，Go 驱动=%s\n", v, driverVersion)
	return nil
}

// appendWithSeq 用显式序号写入：重复序号会被主键约束拒绝。
func appendWithSeq(db *sql.DB, stream, typ string, seq, delta int) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	b, _ := json.Marshal(payload{Delta: delta})
	if _, err = tx.Exec(`INSERT INTO events(stream_id,seq,type,payload) VALUES(?,?,?,?)`,
		stream, seq, typ, string(b)); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	fmt.Printf("已追加 seq=%d type=%s delta=%d\n", seq, typ, delta)
	return nil
}

func appendNext(db *sql.DB, stream, typ string, delta int) error {
	var seq int
	err := db.QueryRow(`SELECT COALESCE(MAX(seq),0)+1 FROM events WHERE stream_id=?`, stream).Scan(&seq)
	if err != nil {
		return err
	}
	return appendWithSeq(db, stream, typ, seq, delta)
}

// compute 从快照序号之后回放，只做加法，不触发任何外部副作用。
func compute(db *sql.DB, stream string, from int) (state, int, error) {
	st := state{}
	rows, err := db.Query(`SELECT payload FROM events WHERE stream_id=? AND seq>? ORDER BY seq`, stream, from)
	if err != nil {
		return st, 0, err
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var raw string
		if err = rows.Scan(&raw); err != nil {
			return st, n, err
		}
		var p payload
		if err = json.Unmarshal([]byte(raw), &p); err != nil {
			return st, n, err
		}
		st.Balance += p.Delta
		n++
	}
	return st, n, rows.Err()
}

func rebuild(db *sql.DB, stream string) error {
	var snapSeq int
	var raw, driver string
	err := db.QueryRow(`SELECT seq,state_json,driver FROM snapshots WHERE stream_id=? ORDER BY seq DESC LIMIT 1`,
		stream).Scan(&snapSeq, &raw, &driver)
	from := 0
	st := state{}
	if err == nil {
		if driver != driverVersion {
			return fmt.Errorf("快照版本不匹配：快照由 %s 写入，当前驱动 %s；拒绝加载，避免按旧格式算错", driver, driverVersion)
		}
		if err = json.Unmarshal([]byte(raw), &st); err != nil {
			return err
		}
		from = snapSeq
	} else if err != sql.ErrNoRows {
		return err
	}
	start := time.Now()
	got, n, err := compute(db, stream, from)
	if err != nil {
		return err
	}
	got.Balance += st.Balance // 快照是起点，尾部增量叠加在它上面
	if from == 0 {
		fmt.Printf("无快照，从头回放 %d 条", n)
	} else {
		fmt.Printf("从快照 seq=%d 回放尾部 %d 条", from, n)
	}
	fmt.Printf("，余额=%d，耗时=%v\n", got.Balance, time.Since(start).Truncate(time.Microsecond))
	return nil
}

func snapshot(db *sql.DB, stream string) error {
	var seq int
	if err := db.QueryRow(`SELECT COALESCE(MAX(seq),0) FROM events WHERE stream_id=?`, stream).Scan(&seq); err != nil {
		return err
	}
	st, _, err := compute(db, stream, 0)
	if err != nil {
		return err
	}
	b, _ := json.Marshal(st)
	_, err = db.Exec(`INSERT OR REPLACE INTO snapshots(stream_id,seq,state_json,driver) VALUES(?,?,?,?)`,
		stream, seq, string(b), driverVersion)
	if err == nil {
		fmt.Printf("已写快照 seq=%d，state=%s\n", seq, string(b))
	}
	return err
}

func rollback(db *sql.DB, stream string, to int) error {
	before, _, err := compute(db, stream, 0)
	if err != nil {
		return err
	}
	for _, q := range []string{
		`DELETE FROM events WHERE stream_id=? AND seq>?`,
		`DELETE FROM snapshots WHERE stream_id=? AND seq>?`,
	} {
		if _, err = db.Exec(q, stream, to); err != nil {
			return err
		}
	}
	after, _, err := compute(db, stream, 0)
	if err != nil {
		return err
	}
	fmt.Printf("已退到 seq=%d：余额 %d → %d（同时删除 seq>%d 的快照）\n", to, before.Balance, after.Balance, to)
	return nil
}

func fail(msg string, err error) {
	fmt.Fprintf(os.Stderr, "ERROR %s: %v\n", msg, err)
	os.Exit(1)
}

func main() {
	dbPath := flag.String("db", "es324.db", "SQLite 数据库文件路径")
	cmd := flag.String("cmd", "init", "init/append/rebuild/snapshot/dup/bad-snapshot/rollback")
	stream := flag.String("stream", "acct-1", "聚合流 ID")
	typ := flag.String("type", "delta", "事件类型")
	delta := flag.Int("delta", 0, "事件增量")
	seq := flag.Int("seq", 2, "dup 使用的重复序号 / rollback 的目标序号")
	flag.Parse()

	db, err := openDB(*dbPath)
	if err != nil {
		fail("open", err)
	}
	defer db.Close()

	switch *cmd {
	case "init":
		if err = initDB(db); err != nil {
			fail("init", err)
		}
	case "append":
		if err = appendNext(db, *stream, *typ, *delta); err != nil {
			fail("append", err)
		}
	case "rebuild":
		if err = rebuild(db, *stream); err != nil {
			fail("rebuild", err)
		}
	case "snapshot":
		if err = snapshot(db, *stream); err != nil {
			fail("snapshot", err)
		}
	case "dup": // 失败路径 1：同一流里写重复序号
		if err = appendWithSeq(db, *stream, *typ, *seq, *delta); err != nil {
			fail("dup", err)
		}
		fmt.Println("意外成功：重复序号没有被引擎拒绝")
	case "bad-snapshot": // 失败路径 2：写入旧驱动格式的快照
		_, err = db.Exec(`INSERT OR REPLACE INTO snapshots(stream_id,seq,state_json,driver) VALUES(?,?,?,?)`,
			*stream, *seq, `{"balance":999}`, "old-driver-v0")
		if err != nil {
			fail("bad-snapshot", err)
		}
		fmt.Printf("已写入旧格式快照 seq=%d（余额 999），下一次 rebuild 会被拒绝\n", *seq)
	case "rollback":
		if err = rollback(db, *stream, *seq); err != nil {
			fail("rollback", err)
		}
	default:
		fail("cmd", fmt.Errorf("未知命令 %s", *cmd))
	}
}
