// 53.7 生产版：用真实 PostgreSQL 演示测试数据的四条路径。
//
//	run-id      : 唯一前缀 + cleanup，跑两轮都不撞、结束无残留
//	collide     : 硬编码 id=1，第二轮撞主键（SQLSTATE 23505）
//	leftover    : 故意不清理，父测试检测到残留并报错
//	dropall     : 可退——按 run-id 前缀批量删除（不碰别的前缀）
package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const table = "users"

type User struct {
	ID        string
	Email     string
	Plan      string
	CreatedAt time.Time
}

func dsn() string {
	if d := os.Getenv("DSN"); d != "" {
		return d
	}
	return "postgres://postgres:test@127.0.0.1:15437/app?sslmode=disable"
}

func connect() (*pgx.Conn, error) {
	// 真实数据库启动要几秒，连接做指数退避重试，而不是一次失败就退出。
	var lastErr error
	for i := 0; i < 10; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		c, err := pgx.Connect(ctx, dsn())
		cancel()
		if err == nil {
			return c, nil
		}
		lastErr = err
		time.Sleep(500 * time.Millisecond)
	}
	return nil, lastErr
}

func ensureTable(ctx context.Context, c *pgx.Conn) error {
	_, err := c.Exec(ctx, `CREATE TABLE IF NOT EXISTS `+table+` (
		id TEXT PRIMARY KEY, email TEXT, plan TEXT, created_at TIMESTAMPTZ)`)
	return err
}

// factory：ID 由 run-id 前缀 + 序号拼出，时间注入，字段可局部覆盖。
type Factory struct {
	prefix string
	seq    int
	now    time.Time
}

func (f *Factory) User(plan string) User {
	f.seq++
	return User{
		ID:        fmt.Sprintf("%s-%04d", f.prefix, f.seq),
		Email:     fmt.Sprintf("%s+%04d@example.test", f.prefix, f.seq),
		Plan:      plan,
		CreatedAt: f.now,
	}
}

func insert(ctx context.Context, c *pgx.Conn, u User) error {
	_, err := c.Exec(ctx,
		`INSERT INTO `+table+` (id, email, plan, created_at) VALUES ($1,$2,$3,$4)`,
		u.ID, u.Email, u.Plan, u.CreatedAt)
	return err
}

func countByPrefix(ctx context.Context, c *pgx.Conn, prefix string) int {
	var n int
	_ = c.QueryRow(ctx, `SELECT count(*) FROM `+table+` WHERE id LIKE $1`, prefix+"-%").Scan(&n)
	return n
}

func sqlstate(err error) string {
	var pgErr *pgconn.PgError
	if e, ok := err.(*pgconn.PgError); ok {
		pgErr = e
		return pgErr.Code
	}
	return ""
}

func main() {
	mode := "run-id"
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}
	ctx := context.Background()
	c, err := connect()
	if err != nil {
		fmt.Printf("连接失败：%v\n", err)
		os.Exit(1)
	}
	defer c.Close(ctx)
	if err := ensureTable(ctx, c); err != nil {
		fmt.Printf("建表失败：%v\n", err)
		os.Exit(1)
	}
	fixed := time.Date(2026, 10, 29, 12, 0, 0, 0, time.UTC)

	switch mode {
	case "run-id":
		runWithRunID(ctx, c, fixed)
	case "collide":
		collide(ctx, c)
	case "leftover":
		leftover(ctx, c, fixed)
	case "dropall":
		// 先造两条 r42 数据、一条别的前缀，证明可退命令只删自己前缀。
		_, _ = c.Exec(ctx, `DELETE FROM `+table+` WHERE id LIKE $1`, "r42-%")
		f := &Factory{prefix: "r42", now: fixed}
		_, _ = c.Exec(ctx, `DELETE FROM `+table+` WHERE id LIKE 'r42-%' OR id LIKE 'keep-%'`)
		_ = insert(ctx, c, f.User("free"))
		_ = insert(ctx, c, f.User("free"))
		// 造一条别人前缀的数据：按 r42 前缀删除时它必须留下。
		_ = insert(ctx, c, User{ID: "keep-0001", Email: "keep@example.test", Plan: "pro", CreatedAt: fixed})
		fmt.Printf("删除前：r42 前缀 %d 条，keep 前缀 %d 条\n",
			countByPrefix(ctx, c, "r42"), countByPrefix(ctx, c, "keep"))
		dropByPrefix(ctx, c, "r42")
		fmt.Printf("删除后：r42 前缀 %d 条，keep 前缀 %d 条（保留其它前缀不受影响）\n",
			countByPrefix(ctx, c, "r42"), countByPrefix(ctx, c, "keep"))
		_, _ = c.Exec(ctx, `DELETE FROM `+table+` WHERE id LIKE 'keep-%'`)
	default:
		fmt.Printf("未知模式：%s\n", mode)
		os.Exit(2)
	}
}

// 成功路径：用 run-id 前缀造数、插入、读回、清理；连跑两轮。
func runWithRunID(ctx context.Context, c *pgx.Conn, fixed time.Time) {
	for round, prefix := range []string{"r42", "r43"} {
		_, _ = c.Exec(ctx, `DELETE FROM `+table+` WHERE id LIKE $1`, prefix+"-%")
		f := &Factory{prefix: prefix, now: fixed}
		want := 3
		for i := 0; i < want; i++ {
			if err := insert(ctx, c, f.User("free")); err != nil {
				fmt.Printf("轮%d 插入失败：%v\n", round+1, err)
				os.Exit(1)
			}
		}
		got := countByPrefix(ctx, c, prefix)
		fmt.Printf("轮%d 前缀=%s 插入 %d 条，读回 %d 条\n", round+1, prefix, want, got)
		rows, _ := c.Query(ctx, `SELECT id, plan FROM `+table+` WHERE id LIKE $1 ORDER BY id`, prefix+"-%")
		for rows.Next() {
			var id, plan string
			_ = rows.Scan(&id, &plan)
			fmt.Printf("  读回 %s plan=%s\n", id, plan)
		}
		rows.Close()
		// cleanup：只删自己这个前缀，不碰别人。
		tag, _ := c.Exec(ctx, `DELETE FROM `+table+` WHERE id LIKE $1`, prefix+"-%")
		fmt.Printf("轮%d cleanup 删除 %d 条，剩余 %d 条\n", round+1, tag.RowsAffected(), countByPrefix(ctx, c, prefix))
	}
}

// 失败路径一：硬编码固定 ID，第二轮撞主键。
func collide(ctx context.Context, c *pgx.Conn) {
	_, _ = c.Exec(ctx, `DELETE FROM `+table+` WHERE id = '1'`)
	fixed := time.Date(2026, 10, 29, 12, 0, 0, 0, time.UTC)
	first := User{ID: "1", Email: "fixed@example.test", Plan: "free", CreatedAt: fixed}
	if err := insert(ctx, c, first); err != nil {
		fmt.Printf("首轮插入失败：%v\n", err)
		os.Exit(1)
	}
	fmt.Println("首轮插入 id=1：OK")
	err := insert(ctx, c, first)
	if err == nil {
		fmt.Println("第二轮插入 id=1：意外成功（演示失败）")
		os.Exit(1)
	}
	detail := err.Error()
	if i := strings.Index(detail, "DETAIL:"); i >= 0 {
		detail = strings.TrimSpace(detail[:i])
	}
	fmt.Printf("第二轮插入 id=1：FAIL state=%s msg=%s\n", sqlstate(err), detail)
	_, _ = c.Exec(ctx, `DELETE FROM `+table+` WHERE id = '1'`)
}

// 失败路径二：故意留一条不清理，父测试检测到残留。
func leftover(ctx context.Context, c *pgx.Conn, fixed time.Time) {
	prefix := "orphan"
	_, _ = c.Exec(ctx, `DELETE FROM `+table+` WHERE id LIKE $1`, prefix+"-%")
	f := &Factory{prefix: prefix, now: fixed}
	_ = insert(ctx, c, f.User("free")) // 造了数据却故意不注册 cleanup
	_ = insert(ctx, c, f.User("pro"))
	n := countByPrefix(ctx, c, prefix)
	fmt.Printf("子测试结束（故意不清理），残留 %d 条\n", n)
	if n != 0 {
		fmt.Printf("父测试 cleanup 检测：FAIL 发现 %d 条残留数据，判定测试隔离被破坏\n", n)
	}
	_, _ = c.Exec(ctx, `DELETE FROM `+table+` WHERE id LIKE $1`, prefix+"-%")
	fmt.Printf("兜底按前缀清理后剩余 %d 条\n", countByPrefix(ctx, c, prefix))
}

// 可退：只删指定前缀，验证不碰其它前缀的数据。
func dropByPrefix(ctx context.Context, c *pgx.Conn, prefix string) {
	tag, err := c.Exec(ctx, `DELETE FROM `+table+` WHERE id LIKE $1`, prefix+"-%")
	if err != nil {
		fmt.Printf("按前缀删除失败：%v\n", err)
		os.Exit(1)
	}
	fmt.Printf("按前缀 %s-%% 批量删除 %d 条\n", prefix, tag.RowsAffected())
}
