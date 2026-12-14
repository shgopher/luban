package main

// 16.6 生产版：MySQL 8.0.46 一主两从 + Redis 7.4.1 会话令牌。
// 三条读路由：none（不保证）、sticky（只 MR）、token（RYW+MR）。
// 失败路径：令牌落后于写（RYW 违例）、令牌回退（MR 违例）、令牌丢失、等待超时。
// 可退：关掉会话令牌（none）即退回普通读写分离；生产上把等待超时换成读主库。

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/redis/go-redis/v9"
)

var (
	master = mustDB("root:luban166@tcp(127.0.0.1:13426)/s166")
	rep1   = mustDB("root:luban166@tcp(127.0.0.1:13427)/s166")
	rep2   = mustDB("root:luban166@tcp(127.0.0.1:13428)/s166")
	rdb    = redis.NewClient(&redis.Options{Addr: "127.0.0.1:16479"})
	ctx    = context.Background()
)

func mustDB(dsn string) *sql.DB {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		panic(err)
	}
	return db
}

func read(db *sql.DB) (int, string) {
	var v int
	var nick string
	if err := db.QueryRow("SELECT version,nickname FROM profile WHERE id=1").Scan(&v, &nick); err != nil {
		panic(err)
	}
	return v, nick
}

func write(v int, nick string) {
	if _, err := master.Exec("UPDATE profile SET version=?,nickname=? WHERE id=1", v, nick); err != nil {
		panic(err)
	}
}

// 会话令牌：Redis 的 string，key 是 session:<用户>，值是「这个会话已见过的最新版本」。
// 为什么放 Redis：令牌要跨请求、跨设备共享；放客户端本地换设备就丢。
func tokenGet(session string) int {
	v, err := rdb.Get(ctx, "session:"+session).Int()
	if err == redis.Nil {
		return 0
	}
	if err != nil {
		panic(err)
	}
	return v
}
func tokenSet(session string, v int) {
	if err := rdb.Set(ctx, "session:"+session, strconv.Itoa(v), 0).Err(); err != nil {
		panic(err)
	}
}

// 版本等待：副本追到令牌要求的版本才读，最多等 2 秒；超时返回 -1（生产上这里改读主库）。
func waitReplica(db *sql.DB, want int) int {
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		v, _ := read(db)
		if v >= want {
			return v
		}
		time.Sleep(50 * time.Millisecond)
	}
	return -1
}

func show(tag string, v int, nick string) {
	fmt.Printf("%-28s version=%d nickname=%s\n", tag, v, nick)
}

func show2(tag string, db *sql.DB) {
	v, nick := read(db)
	show(tag, v, nick)
}

func main() {
	fmt.Println("=== P0 环境 ===")
	var ver string
	if err := master.QueryRow("SELECT VERSION()").Scan(&ver); err != nil {
		panic(err)
	}
	fmt.Printf("MySQL %s · Redis 7.4.1（会话令牌）\n", ver)

	// 复位：主库回到 version=1，两个从库等待追平，清空会话令牌。
	fmt.Println("\n=== P1 复位到 version=1，两个从库追平 ===")
	write(1, "旧昵称")
	for _, db := range []*sql.DB{rep1, rep2} {
		for {
			v, _ := read(db)
			if v == 1 {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	rdb.Del(ctx, "session:u1")
	show2("master/reset", master)
	show2("rep1/reset", rep1)
	show2("rep2/reset", rep2)

	// 从「两个从库都追平」开始，读己之写本来是成立的。下面停掉 rep2 的重放线程，
	// 模拟「写完立刻读，读落在还没追上的副本」这个最常见的事故现场。
	fmt.Println("\n=== P2 停 rep2 重放线程，制造复制延迟 ===")
	if _, err := rep2.Exec("STOP REPLICA SQL_THREAD"); err != nil {
		panic(err)
	}
	fmt.Println("MySQL 侧执行：STOP REPLICA SQL_THREAD;（只停重放，I/O 线程仍在拉日志）")

	fmt.Println("\n=== P3 无令牌：写完立刻读，随机落到 rep2 ===")
	write(2, "新昵称")
	v2, n2 := read(rep2)
	show("read/no-token/rep2", v2, n2)
	show2("read/master", master)
	fmt.Println("↑ 写己之写违例：写返回后读自己的数据，拿到的还是旧值")

	fmt.Println("\n=== P4 粘性路由：会话固定在 rep2，单调读成立但读己之写仍违例 ===")
	vSticky1, _ := read(rep2)
	vSticky2, _ := read(rep2)
	show("read/sticky/rep2#1", vSticky1, "")
	show("read/sticky/rep2#2", vSticky2, "")
	fmt.Println("↑ 单调读成立：同一个副本版本只增不减（1→1）；但它是旧副本，读己之写照样违例")

	fmt.Println("\n=== P5 单调读违例：先读新副本 rep1，再读旧副本 rep2 ===")
	// 等 rep1 追到 version=2：模拟会话第一次读落在已追上的副本上。
	for {
		v, _ := read(rep1)
		if v >= 2 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	vNew, _ := read(rep1)
	vOld, _ := read(rep2)
	show("read/cross-replica#1", vNew, "")
	show("read/cross-replica#2", vOld, "")
	fmt.Printf("↑ 版本从 %d 退到 %d：单调读被破坏\n", vNew, vOld)

	fmt.Println("\n=== P6 令牌路由：读前先确认副本追到令牌版本，不满足就等/回主库 ===")
	tokenSet("u1", 2) // 模拟「写返回后把 version=2 写进令牌」
	tok := tokenGet("u1")
	fmt.Printf("session:u1 token=%d\n", tok)
	got := waitReplica(rep2, tok)
	if got < 0 {
		show2("read/token/rep2/timeout->fallback-master", master)
		fmt.Println("↑ 可退：等待超时改读主库，宁可多花一次往返也不读到旧值")
	} else {
		show("read/token/rep2", got, "")
	}

	fmt.Println("\n=== P7 失败路径一：令牌被删（换设备/会话过期）===")
	rdb.Del(ctx, "session:u1")
	show2("read/token-missing/rep2", rep2)
	fmt.Println("↑ 令牌丢失后退回无保证状态，等价于 P3")

	fmt.Println("\n=== P8 失败路径二：令牌比副本新，但副本始终追不上 → 等待超时 ===")
	tokenSet("u1", 99) // 模拟「令牌指向一个还不存在/永远追不上的版本」
	fmt.Printf("session:u1 token=%d（写入从未发生的版本）\n", tokenGet("u1"))
	r := waitReplica(rep2, 99)
	fmt.Printf("waitReplica(rep2, 99) = %d（-1 表示 2 秒内始终没追上）\n", r)
	fmt.Println("↑ 生产上此时必须读主库或直接失败，不能假装满足令牌返回旧值")

	fmt.Println("\n=== P9 可退：关掉令牌逻辑，退回普通读写分离 ===")
	fmt.Println("只保留 none 路由即可（P3），代价是放弃 RYW/MR 承诺；")
	fmt.Println("恢复的方式是把 session token 重新写回 Redis 并启用 waitReplica。")
}
