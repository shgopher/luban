// 44.23 未读数系统 · 生产版（真实 Redis + 真实 MySQL）
// 用 go-sql-driver/mysql 连 MySQL，用标准库手写 RESP 连 Redis（省去第三方依赖）。
// 对应正文"生产版"一节；实测回显见 raw/remote-2026-12-13.txt。
package main

import (
	"bufio"
	"database/sql"
	"fmt"
	"net"
	"strconv"
	"strings"

	_ "github.com/go-sql-driver/mysql"
)

// ---------- 极简 RESP 客户端：够用即可，展示客户端真正发了什么 ----------
type redisClient struct{ conn net.Conn }

func dialRedis(addr string) (*redisClient, error) {
	c, err := net.Dial("tcp", addr)
	if err != nil {
		return nil, err
	}
	return &redisClient{conn: c}, nil
}

// 发送一组参数，返回 RESP 回复里的数据部分。
// 注意：bulk string 是两行——第一行 $长度，第二行才是数据；只读第一行会把"长度"当成值。
func (r *redisClient) cmd(args ...string) (string, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, a := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(a), a)
	}
	if _, err := r.conn.Write([]byte(b.String())); err != nil {
		return "", err
	}
	br := bufio.NewReader(r.conn)
	line, err := br.ReadString('\n')
	if err != nil {
		return "", err
	}
	line = strings.TrimRight(line, "\r\n")
	if strings.HasPrefix(line, "$") && line != "$-1" {
		// bulk string：再读一行数据
		data, err := br.ReadString('\n')
		if err != nil {
			return "", err
		}
		return strings.TrimRight(data, "\r\n"), nil
	}
	return line, nil
}

// 偏移量方案：从 Redis HASH 读"读到哪儿"，算未读
func redisUnread(redisAddr string, latestID int64, user string) (int64, error) {
	c, err := dialRedis(redisAddr)
	if err != nil {
		return 0, err
	}
	defer c.conn.Close()
	reply, err := c.cmd("HGET", "unread:"+user, "notice")
	if err != nil {
		return 0, err
	}
	if reply == "$-1" || reply == "" { // nil bulk string：新用户
		return 0, nil
	}
	seen, err := strconv.ParseInt(reply, 10, 64)
	if err != nil {
		return 0, err
	}
	if latestID <= seen {
		return 0, nil
	}
	return latestID - seen, nil
}

// 严格去重方案：MySQL 联合唯一键，count(is_read=0) 即未读
func mysqlUnread(db *sql.DB, userID int64) (int64, error) {
	var n int64
	err := db.QueryRow(
		"SELECT COUNT(*) FROM unread.unread_event WHERE user_id=? AND is_read=0", userID,
	).Scan(&n)
	return n, err
}

func main() {
	redisAddr := "172.17.0.6:6379" // 实测容器 IP；生产用配置中心注入
	mysqlDSN := "root:luban4423pwd@tcp(172.17.0.16:3306)/unread"

	// 方案一：偏移量。先写死初值，保证任何人重跑都得到同一个结果。
	c, _ := dialRedis(redisAddr)
	_, _ = c.cmd("HSET", "unread:u1001", "notice", "1024") // u1001 读到 1024
	c.conn.Close()
	n1, err := redisUnread(redisAddr, 1030, "u1001") // 全局最新 1030
	fmt.Printf("[偏移量] Redis HGET + 差值 → u1001 未读 = %d (err=%v)\n", n1, err)

	// 方案三：严格去重表。先重置已读标记，保证重跑结果一致。
	db, err := sql.Open("mysql", mysqlDSN)
	if err != nil {
		panic(err)
	}
	defer db.Close()
	_, _ = db.Exec("UPDATE unread.unread_event SET is_read=0 WHERE user_id=1001")
	n2, err := mysqlUnread(db, 1001)
	fmt.Printf("[严格去重] MySQL COUNT(is_read=0) → u1001 未读 = %d (err=%v)\n", n2, err)

	// 失败路径：重复键不带 IGNORE → 1062
	_, err = db.Exec("INSERT INTO unread.unread_event(user_id,event_id,content) VALUES(?,?,?)",
		1001, 5001, "重复投递")
	fmt.Printf("[失败路径] 重复键 INSERT → err = %v\n", err)
}
