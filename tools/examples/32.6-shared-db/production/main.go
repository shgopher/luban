package main

import (
	"database/sql"
	"fmt"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib"
)

const (
	sharedJoin = `SELECT o.id, u.name FROM s326_sales.orders o
JOIN s326_identity.users u ON u.id = o.buyer_id WHERE o.id = 1001`
	snapshotRead = `SELECT id, buyer_name FROM s326_sales.orders WHERE id = 1001`
	crossDBJoin  = `SELECT o.id, u.name FROM s326_sales.orders o
JOIN lab326_users.s326_identity.users u ON u.id = o.buyer_id WHERE o.id = 1001`
)

func main() {
	mode := os.Getenv("MODE")
	dsn := os.Getenv("PG_DSN")
	if dsn == "" {
		fmt.Println("缺少 PG_DSN，按 README 设置连接串")
		return
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		fmt.Printf("连接失败：%v\n", err)
		return
	}
	defer db.Close()

	query := sharedJoin
	switch mode {
	case "shared", "limited":
		query = sharedJoin
	case "snapshot":
		query = snapshotRead
	case "separate":
		query = crossDBJoin
	default:
		fmt.Println("MODE 只能是 shared / limited / snapshot / separate")
		return
	}

	var id int64
	var name string
	err = db.QueryRow(query).Scan(&id, &name)
	if err != nil {
		fmt.Printf("%s: 失败：%v\n", mode, err)
		if mode == "limited" {
			fmt.Println("降级：切 MODE=snapshot，只读订单库里的 buyer_name 快照")
		}
		return
	}
	fmt.Printf("%s: id=%d buyer_name=%s\n", mode, id, name)
}
