package main

import (
	"context"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5"
)

type User struct{ Name string }

type UserRepo struct{ conn *pgx.Conn }

// Insert 用真实 Postgres 占位符 $1；mock 里我们假设它永远返回 nil
func (r *UserRepo) Insert(ctx context.Context, u User) error {
	_, err := r.conn.Exec(ctx, `INSERT INTO users (name) VALUES ($1)`, u.Name)
	return err
}

func main() {
	ctx := context.Background()
	dsn := os.Getenv("DSN")
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		fmt.Println("CONNECT_FAIL:", err)
		os.Exit(1)
	}
	defer conn.Close(ctx)
	fmt.Println("CONNECT: 真实 Postgres 已连上")

	if _, err := conn.Exec(ctx, `DROP TABLE IF EXISTS users`); err != nil {
		fmt.Println("DROP_FAIL:", err)
		os.Exit(1)
	}
	if _, err := conn.Exec(ctx, `CREATE TABLE users (id BIGSERIAL PRIMARY KEY, name TEXT)`); err != nil {
		fmt.Println("CREATE_FAIL:", err)
		os.Exit(1)
	}

	repo := &UserRepo{conn: conn}
	if err := repo.Insert(ctx, User{Name: "张三"}); err != nil {
		fmt.Println("INSERT_FAIL:", err)
		os.Exit(1)
	}
	var name string
	if err := conn.QueryRow(ctx, `SELECT name FROM users WHERE id = 1`).Scan(&name); err != nil {
		fmt.Println("SCAN_FAIL:", err)
		os.Exit(1)
	}
	fmt.Printf("PASS: INSERT $1 + 读回 name=%s\n", name)

	// 失败路径 1：SQLite 的 INSERT OR REPLACE 在真实 Postgres 上是语法错误
	_, err = conn.Exec(ctx, `INSERT OR REPLACE INTO users (id, name) VALUES (1, '李四')`)
	if err == nil {
		fmt.Println("DIALECT_FAIL: 期望报错却成功——内存库替身会骗过你")
		os.Exit(1)
	}
	fmt.Println("DIALECT_REJECT: 真实 Postgres 拒绝了 SQLite 方言")
	fmt.Println("ERROR:", err)

	// 失败路径 2：把 $1 换成 mock 里常用的 ? 占位符
	_, err = conn.Exec(ctx, `INSERT INTO users (name) VALUES (?)`, "王五")
	if err == nil {
		fmt.Println("PLACEHOLDER_FAIL: 期望报错却成功")
		os.Exit(1)
	}
	fmt.Println("PLACEHOLDER_REJECT: 真实 Postgres 拒绝 ? 占位符")
	fmt.Println("ERROR:", err)

	fmt.Println("ALL_DONE: exit 0")
}
