// 生产版：PostgreSQL 16.4 上把占位、业务、结果放进同一个事务。
// 用法：IDEM_DB_DSN='postgres://...' go run . <key> <request_hash> [amount_cent]
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strconv"

	_ "github.com/lib/pq"
)

const scope = "pay"

func main() {
	dsn := os.Getenv("IDEM_DB_DSN")
	if dsn == "" {
		fmt.Println("缺少 IDEM_DB_DSN")
		os.Exit(2)
	}
	key := "order-9527/PAY"
	if len(os.Args) > 1 {
		key = os.Args[1]
	}
	hash := "h1"
	if len(os.Args) > 2 {
		hash = os.Args[2]
	}
	amount := int64(10)
	if len(os.Args) > 3 {
		if v, err := strconv.ParseInt(os.Args[3], 10, 64); err == nil {
			amount = v
		}
	}

	if os.Getenv("IDEM_DRY_RUN") == "1" {
		fmt.Printf("DRY-RUN 不写库：key=%s hash=%s amount=%d；将执行 INSERT idempotency(PENDING) → UPDATE accounts → UPDATE idempotency(DONE) → COMMIT\n", key, hash, amount)
		return
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		panic(err)
	}
	defer db.Close()
	ctx := context.Background()
	user := os.Getenv("IDEM_USER")
	if user == "" {
		user = "u-1"
	}
	fmt.Println(handle(ctx, db, user, key, hash, amount))
}

func handle(ctx context.Context, db *sql.DB, user, key, hash string, amount int64) string {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return "500 开启事务失败：" + err.Error()
	}
	defer tx.Rollback()

	var status string
	err = tx.QueryRowContext(ctx, `
		INSERT INTO idempotency (scope, key, request_hash, status, http_status, expires_at)
		VALUES ($1, $2, $3, 'PENDING', NULL, now() + interval '48 hours')
		ON CONFLICT (scope, key) DO NOTHING
		RETURNING status`, scope, key, hash).Scan(&status)

	if errors.Is(err, sql.ErrNoRows) {
		tx.Rollback()
		var oldHash, response string
		var httpStatus int
		err := db.QueryRowContext(ctx, `
			SELECT request_hash, COALESCE(http_status, 0), COALESCE(response, '')
			FROM idempotency WHERE scope = $1 AND key = $2`, scope, key).Scan(&oldHash, &httpStatus, &response)
		if err != nil {
			return "500 读旧结果失败：" + err.Error()
		}
		if oldHash != hash {
			return fmt.Sprintf("409 同键不同参数：首次 hash=%s，本次 hash=%s", oldHash, hash)
		}
		return fmt.Sprintf("%d 重复请求返回首次结果：%s", httpStatus, response)
	}
	if err != nil {
		return "500 占位失败：" + err.Error()
	}

	res, err := tx.ExecContext(ctx, `
		UPDATE accounts SET balance_cent = balance_cent - $2
		WHERE user_id = $1 AND balance_cent >= $2`, user, amount)
	if err != nil {
		return "500 扣款失败：" + err.Error()
	}
	n, _ := res.RowsAffected()

	httpStatus, status, response := 200, "DONE", ""
	if n == 0 {
		httpStatus, status, response = 422, "FAILED", "REJECTED: 余额不足"
	} else {
		var balance int64
		if err := tx.QueryRowContext(ctx, `SELECT balance_cent FROM accounts WHERE user_id = $1`, user).Scan(&balance); err != nil {
			return "500 读余额失败：" + err.Error()
		}
		response = fmt.Sprintf("OK: 扣款 %d 分，余额 %d", amount, balance)
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE idempotency SET status = $1, http_status = $2, response = $3
		WHERE scope = $4 AND key = $5`, status, httpStatus, response, scope, key); err != nil {
		return "500 写结果失败：" + err.Error()
	}
	if err := tx.Commit(); err != nil {
		return "500 提交失败：" + err.Error()
	}
	return fmt.Sprintf("%d 首次执行：%s（status=%s）", httpStatus, response, status)
}
