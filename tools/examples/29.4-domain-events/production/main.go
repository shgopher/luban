// 29.4 生产版：真 MySQL 8.0.46（订单 + outbox 同事务）+ 真 Redis 7.4.1 Stream（投递）。
// 只创建/写入自己的库表与 Stream，不做任何删除；dry-run 与 rollback-tx 是可退路径。
package main

import (
	"bufio"
	"database/sql"
	"flag"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"

	_ "github.com/go-sql-driver/mysql"
)

const (
	stream = "stream:29.4:order"
	group  = "g294"
)

type reply struct {
	kind byte
	str  string
	num  int64
	arr  []reply
}

type redisClient struct {
	conn net.Conn
	r    *bufio.Reader
}

func readReply(r *bufio.Reader) (reply, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return reply{}, err
	}
	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return reply{}, fmt.Errorf("empty resp line")
	}
	switch line[0] {
	case '+', '-':
		return reply{kind: line[0], str: line[1:]}, nil
	case ':':
		n, err := strconv.ParseInt(line[1:], 10, 64)
		return reply{kind: ':', num: n}, err
	case '$':
		n, err := strconv.Atoi(line[1:])
		if err != nil {
			return reply{}, err
		}
		if n < 0 {
			return reply{kind: '$', str: ""}, nil
		}
		buf := make([]byte, n+2)
		if _, err := readFull(r, buf); err != nil {
			return reply{}, err
		}
		return reply{kind: '$', str: string(buf[:n])}, nil
	case '*':
		n, err := strconv.Atoi(line[1:])
		if err != nil {
			return reply{}, err
		}
		v := reply{kind: '*', arr: make([]reply, 0, n)}
		for i := 0; i < n; i++ {
			sub, err := readReply(r)
			if err != nil {
				return reply{}, err
			}
			v.arr = append(v.arr, sub)
		}
		return v, nil
	default:
		return reply{}, fmt.Errorf("unknown resp type %q", line[0])
	}
}

func readFull(r *bufio.Reader, buf []byte) (int, error) {
	got := 0
	for got < len(buf) {
		n, err := r.Read(buf[got:])
		got += n
		if err != nil {
			return got, err
		}
	}
	return got, nil
}

func dialRedis(addr string) (*redisClient, error) {
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		return nil, err
	}
	return &redisClient{conn: conn, r: bufio.NewReader(conn)}, nil
}

func (c *redisClient) cmd(args ...string) (reply, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, a := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(a), a)
	}
	if _, err := c.conn.Write([]byte(b.String())); err != nil {
		return reply{}, err
	}
	return readReply(c.r)
}

func (c *redisClient) ensureGroup() error {
	v, err := c.cmd("XGROUP", "CREATE", stream, group, "0", "MKSTREAM")
	if err != nil {
		return err
	}
	if v.kind == '-' && !strings.HasPrefix(v.str, "BUSYGROUP") {
		return fmt.Errorf("xgroup: %s", v.str)
	}
	return nil
}

func (c *redisClient) publish(id, typ, payload, trace string) (string, error) {
	v, err := c.cmd("XADD", stream, "*", "event_id", id, "type", typ, "payload", payload, "trace_id", trace)
	if err != nil {
		return "", err
	}
	if v.kind == '-' {
		return "", fmt.Errorf("xadd: %s", v.str)
	}
	return v.str, nil
}

// readOne 用 XREADGROUP 读一条；pending=true 读已投递未确认的消息，演示重投。
func (c *redisClient) readOne(pending bool) (string, string, string, string, bool, error) {
	which := ">"
	if pending {
		which = "0"
	}
	v, err := c.cmd("XREADGROUP", "GROUP", group, "consumer-1", "COUNT", "1", "STREAMS", stream, which)
	if err != nil {
		return "", "", "", "", false, err
	}
	if v.kind == '-' {
		return "", "", "", "", false, fmt.Errorf("xreadgroup: %s", v.str)
	}
	if len(v.arr) == 0 || len(v.arr[0].arr) < 2 || len(v.arr[0].arr[1].arr) == 0 {
		return "", "", "", "", false, nil
	}
	item := v.arr[0].arr[1].arr[0]
	if len(item.arr) < 2 {
		return "", "", "", "", false, nil
	}
	fields := item.arr[1].arr
	kv := map[string]string{}
	for i := 0; i+1 < len(fields); i += 2 {
		kv[fields[i].str] = fields[i+1].str
	}
	return item.arr[0].str, kv["event_id"], kv["type"], kv["payload"], true, nil
}

func (c *redisClient) ack(id string) (int64, error) {
	v, err := c.cmd("XACK", stream, group, id)
	if err != nil {
		return 0, err
	}
	return v.num, nil
}

func openDB(dsn string) (*sql.DB, error) {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		return nil, err
	}
	return db, nil
}

func ensureSchema(db *sql.DB) error {
	ddl := []string{
		`CREATE TABLE IF NOT EXISTS orders294 (id VARCHAR(32) PRIMARY KEY, status VARCHAR(32) NOT NULL, version INT NOT NULL, occurred_at VARCHAR(40) NOT NULL, trace_id VARCHAR(64) NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS outbox294 (event_id VARCHAR(64) PRIMARY KEY, type VARCHAR(64) NOT NULL, aggregate_id VARCHAR(32) NOT NULL, aggregate_version INT NOT NULL, occurred_at VARCHAR(40) NOT NULL, payload VARCHAR(256) NOT NULL, trace_id VARCHAR(64) NOT NULL, sent TINYINT NOT NULL DEFAULT 0, stream_id VARCHAR(64) NOT NULL DEFAULT '')`,
		`CREATE TABLE IF NOT EXISTS processed294 (event_id VARCHAR(64) PRIMARY KEY, handled_at VARCHAR(40) NOT NULL)`,
	}
	for _, q := range ddl {
		if _, err := db.Exec(q); err != nil {
			return err
		}
	}
	return nil
}

func count(db *sql.DB, q string) int {
	var n int
	if err := db.QueryRow(q).Scan(&n); err != nil {
		return -1
	}
	return n
}

func state(db *sql.DB) {
	fmt.Printf("[state] orders=%d outbox_sent=%d outbox_pending=%d processed=%d\n",
		count(db, "SELECT COUNT(*) FROM orders294"),
		count(db, "SELECT COUNT(*) FROM outbox294 WHERE sent=1"),
		count(db, "SELECT COUNT(*) FROM outbox294 WHERE sent=0"),
		count(db, "SELECT COUNT(*) FROM processed294"))
}

func place(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT INTO orders294 VALUES (?,?,?,?,?) ON DUPLICATE KEY UPDATE status=VALUES(status)`,
		"ord-1001", "placed", 1, "2026-10-29T20:43:57+08:00", "4bf92f")
	if err == nil {
		_, err = tx.Exec(`INSERT IGNORE INTO outbox294 (event_id,type,aggregate_id,aggregate_version,occurred_at,payload,trace_id) VALUES (?,?,?,?,?,?,?)`,
			"evt-001", "OrderPlaced", "ord-1001", 1, "2026-10-29T20:43:57+08:00", "sku=sku-9,qty=2", "4bf92f")
	}
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	state(db)
	return nil
}

func relay(db *sql.DB, redisAddr string) error {
	c, err := dialRedis(redisAddr)
	if err != nil {
		return err
	}
	defer c.conn.Close()
	if err := c.ensureGroup(); err != nil {
		return err
	}
	rows, err := db.Query(`SELECT event_id,type,payload,trace_id FROM outbox294 WHERE sent=0 ORDER BY event_id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type row struct{ id, typ, payload, trace string }
	var pending []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.typ, &r.payload, &r.trace); err != nil {
			return err
		}
		pending = append(pending, r)
	}
	for _, r := range pending {
		sid, err := c.publish(r.id, r.typ, r.payload, r.trace)
		if err != nil {
			return fmt.Errorf("publish %s: %w", r.id, err)
		}
		if _, err := db.Exec(`UPDATE outbox294 SET sent=1, stream_id=? WHERE event_id=?`, sid, r.id); err != nil {
			return err
		}
		fmt.Printf("[relay] published %s stream_id=%s sent=1\n", r.id, sid)
	}
	state(db)
	return nil
}

func consume(db *sql.DB, redisAddr string, pending, skipAck bool) error {
	c, err := dialRedis(redisAddr)
	if err != nil {
		return err
	}
	defer c.conn.Close()
	if err := c.ensureGroup(); err != nil {
		return err
	}
	sid, id, typ, payload, ok, err := c.readOne(pending)
	if err != nil {
		return err
	}
	if !ok {
		fmt.Println("[consume] 没有可处理的消息")
		return nil
	}
	res, err := db.Exec(`INSERT IGNORE INTO processed294 VALUES (?,?)`, id, "2026-10-29T20:43:57+08:00")
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 1 {
		fmt.Printf("[consume] 处理 %s type=%s payload=%s new=1\n", id, typ, payload)
	} else {
		fmt.Printf("[consume] 跳过重复 %s new=0（幂等）\n", id)
	}
	if skipAck {
		fmt.Printf("[consume] stream_id=%s ack 未执行（注入故障：消费者在 ack 前崩溃）\n", sid)
		return nil
	}
	acked, err := c.ack(sid)
	if err != nil {
		return err
	}
	fmt.Printf("[consume] stream_id=%s ack=%d\n", sid, acked)
	return nil
}

func rollbackTx(db *sql.DB) error {
	before := count(db, "SELECT COUNT(*) FROM orders294")
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO orders294 VALUES (?,?,?,?,?)`, "ord-tx-demo", "placed", 1, "2026-10-29T20:43:57+08:00", "4bf92f"); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Rollback(); err != nil {
		return err
	}
	after := count(db, "SELECT COUNT(*) FROM orders294")
	fmt.Printf("[rollback-tx] before=%d after=%d rollback=ok（没有删除任何行）\n", before, after)
	return nil
}

func main() {
	mode := flag.String("mode", "state", "place | relay | consume | consume-noack | redeliver | state | dry-run | rollback-tx | fail-mysql | fail-redis")
	dsn := flag.String("dsn", "root:lab303pass@tcp(127.0.0.1:33394)/lab294?parseTime=true", "MySQL DSN")
	redisAddr := flag.String("redis", "127.0.0.1:56394", "Redis addr")
	flag.Parse()

	if *mode == "dry-run" {
		fmt.Println("[dry-run] BEGIN;")
		fmt.Println("[dry-run] INSERT INTO orders294 VALUES ('ord-1001','placed',1,'2026-10-29T20:43:57+08:00','4bf92f');")
		fmt.Println("[dry-run] INSERT INTO outbox294 (event_id,type,aggregate_id,aggregate_version,occurred_at,payload,trace_id) VALUES ('evt-001','OrderPlaced','ord-1001',1,'2026-10-29T20:43:57+08:00','sku=sku-9,qty=2','4bf92f');")
		fmt.Println("[dry-run] COMMIT;  -- 未连接数据库，未写任何行")
		return
	}
	if *mode == "fail-mysql" {
		*dsn = "root:lab303pass@tcp(127.0.0.1:33395)/lab294?parseTime=true"
	}
	if *mode == "fail-redis" {
		*redisAddr = "127.0.0.1:1"
	}
	db, err := openDB(*dsn)
	if err != nil {
		fmt.Printf("[error] mysql: %v\n", err)
		os.Exit(2)
	}
	defer db.Close()
	if err := ensureSchema(db); err != nil {
		fmt.Printf("[error] schema: %v\n", err)
		os.Exit(2)
	}
	switch *mode {
	case "state":
		state(db)
	case "place":
		err = place(db)
	case "relay", "fail-redis":
		err = relay(db, *redisAddr)
	case "consume":
		err = consume(db, *redisAddr, false, false)
	case "consume-noack":
		err = consume(db, *redisAddr, false, true)
	case "redeliver":
		err = consume(db, *redisAddr, true, false)
	case "rollback-tx":
		err = rollbackTx(db)
	default:
		fmt.Printf("[error] unknown mode %s\n", *mode)
		os.Exit(2)
	}
	if err != nil {
		fmt.Printf("[error] %s: %v\n", *mode, err)
		os.Exit(2)
	}
}
