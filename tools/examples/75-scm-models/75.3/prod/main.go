package main

import (
	"database/sql"
	_ "embed"
	"fmt"
	"os"
	"sync"
	"sync/atomic"

	_ "github.com/lib/pq"
)

//go:embed schema.sql
var schemaSQL string

func check(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://postgres:luban753@luban753-pg:5432/wms?sslmode=disable&connect_timeout=3"
	}
	db, err := sql.Open("postgres", dsn)
	if err == nil {
		err = db.Ping()
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "数据库不可用，拒绝启动：%v\n", err)
		os.Exit(1)
	}
	if _, err := db.Exec(schemaSQL); err != nil {
		fmt.Fprintf(os.Stderr, "初始化表失败：%v\n", err)
		os.Exit(1)
	}

	if os.Getenv("DRY_RUN") == "1" {
		runDryRun(db)
		return
	}

	section1Recommend(db)
	section2Oversell(db)
	section3Retry(db)
	section4Prod(db)
}

func section1Recommend(db *sql.DB) {
	fmt.Println("=== 1. 按 ABC 分区与温区推荐库位（上架用）===")
	for _, sku := range []int{1, 50, 90} {
		var abc, temp string
		check(db.QueryRow(`SELECT abc, temp_zone FROM sku WHERE sku_id=$1`, sku).Scan(&abc, &temp))
		var binID, zone int
		var binTemp string
		var free int
		err := db.QueryRow(`
			SELECT b.bin_id, b.zone, b.temp_zone,
			       b.capacity - COALESCE((SELECT SUM(s.qty) FROM stock s WHERE s.bin_id=b.bin_id), 0)
			FROM bin b
			WHERE b.temp_zone = $1
			  AND b.zone BETWEEN CASE $2 WHEN 'A' THEN 0 WHEN 'B' THEN 2 ELSE 4 END
			                AND CASE $2 WHEN 'A' THEN 1 WHEN 'B' THEN 3 ELSE 5 END
			ORDER BY b.zone, b.bin_id
			LIMIT 1`, temp, abc).Scan(&binID, &zone, &binTemp, &free)
		check(err)
		fmt.Printf("SKU %d（%s 类，%s）→ 推荐库位 %d（%d 区，%s，可用 %d）\n", sku, abc, temp, binID, zone, binTemp, free)
	}
	fmt.Println()
}

func section2Oversell(db *sql.DB) {
	fmt.Println("=== 失败路径 1：先查后扣、没有行锁（并发拣选同一库位）===")
	var qty0 int
	check(db.QueryRow(`SELECT qty FROM stock_naive WHERE sku_id=1 AND bin_id=1`).Scan(&qty0))
	fmt.Printf("对照表库存快照：SKU 1 @ 库位 1 = %d 件\n", qty0)

	const n = 10
	var wg, readDone sync.WaitGroup
	ready := make(chan struct{})
	readDone.Add(n)
	var passed int32
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tx, err := db.Begin()
			check(err)
			defer tx.Rollback()
			var qty int
			check(tx.QueryRow(`SELECT qty FROM stock_naive WHERE sku_id=1 AND bin_id=1`).Scan(&qty))
			readDone.Done() // 10 个事务都读到 1 件后，再一起写
			<-ready
			if qty >= 1 {
				_, err = tx.Exec(`UPDATE stock_naive SET qty = qty - 1 WHERE sku_id=1 AND bin_id=1`)
				check(err)
				atomic.AddInt32(&passed, 1)
			}
			check(tx.Commit())
		}()
	}
	readDone.Wait()
	close(ready)
	wg.Wait()
	var left int
	check(db.QueryRow(`SELECT qty FROM stock_naive WHERE sku_id=1 AND bin_id=1`).Scan(&left))
	fmt.Printf("%d 个拣选员都读到 1 件、都通过检查：放行 %d 笔，库存 %d 件\n\n", n, passed, left)
}

func section3Retry(db *sql.DB) {
	fmt.Println("=== 失败路径 2：网络重试重发同一拣选任务（没有幂等）===")
	pick := func() int {
		tx, err := db.Begin()
		check(err)
		defer tx.Rollback()
		var qty int
		check(tx.QueryRow(`SELECT qty FROM stock_naive WHERE sku_id=50 AND bin_id=5`).Scan(&qty))
		_, err = tx.Exec(`UPDATE stock_naive SET qty = qty - 1 WHERE sku_id=50 AND bin_id=5`)
		check(err)
		check(tx.Commit())
		return qty - 1
	}
	fmt.Printf("任务 pick-001 第一次：库存 5 → %d\n", pick())
	fmt.Printf("任务 pick-001 第二次（超时重试）：库存 4 → %d（同一任务被扣了两次）\n\n", pick())
}

// pickProd 是生产做法：行锁串行化 + pick_task 唯一键幂等 + 扣减与动碰盘点同事务
func pickProd(db *sql.DB, taskID string, sku, bin, qty int, dryRun bool) (string, error) {
	tx, err := db.Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()

	var left int
	if err := tx.QueryRow(`SELECT qty FROM stock WHERE sku_id=$1 AND bin_id=$2 FOR UPDATE`, sku, bin).Scan(&left); err != nil {
		if err == sql.ErrNoRows {
			return "无库存记录", nil
		}
		return "", err
	}
	if left < qty {
		return "库存不足", nil
	}
	res, err := tx.Exec(`INSERT INTO pick_task(task_id, wave_id, sku_id, bin_id, qty)
		VALUES($1, 'wave-20261218', $2, $3, $4) ON CONFLICT (task_id) DO NOTHING`, taskID, sku, bin, qty)
	if err != nil {
		return "", err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return "重复（幂等命中，不重复扣）", nil
	}
	if _, err := tx.Exec(`UPDATE stock SET qty = qty - $3 WHERE sku_id=$1 AND bin_id=$2`, sku, bin, qty); err != nil {
		return "", err
	}
	if _, err := tx.Exec(`INSERT INTO count_task(bin_id, sku_id, book_qty) VALUES($1, $2, $3)`, bin, sku, left-qty); err != nil {
		return "", err
	}
	if dryRun {
		return "dry-run 可扣（事务已回滚）", nil
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return "扣减成功", nil
}

func resetDemo(db *sql.DB) {
	_, err := db.Exec(`UPDATE stock SET qty=5 WHERE sku_id=1 AND bin_id=1; DELETE FROM pick_task; DELETE FROM count_task;`)
	check(err)
}

func stockOf(db *sql.DB, sku, bin int) int {
	var q int
	check(db.QueryRow(`SELECT qty FROM stock WHERE sku_id=$1 AND bin_id=$2`, sku, bin).Scan(&q))
	return q
}

func section4Prod(db *sql.DB) {
	fmt.Println("=== 生产做法：行锁 + 唯一键幂等 + 动碰盘点同事务 ===")
	resetDemo(db)
	fmt.Printf("初始库存：SKU 1 @ 库位 1 = %d 件\n", stockOf(db, 1, 1))

	msg, err := pickProd(db, "pick-001", 1, 1, 1, false)
	check(err)
	fmt.Printf("pick-001 第一次：%s，库存 %d 件\n", msg, stockOf(db, 1, 1))
	msg, err = pickProd(db, "pick-001", 1, 1, 1, false)
	check(err)
	var ct int
	check(db.QueryRow(`SELECT count(*) FROM count_task`).Scan(&ct))
	fmt.Printf("pick-001 第二次（重试）：%s，库存 %d 件，动碰盘点任务 %d 条\n", msg, stockOf(db, 1, 1), ct)

	// 回滚一条已提交的拣选：补偿事务把库存加回去，并删掉任务与盘点任务
	tx, err := db.Begin()
	check(err)
	_, err = tx.Exec(`UPDATE stock SET qty = qty + 1 WHERE sku_id=1 AND bin_id=1`)
	check(err)
	_, err = tx.Exec(`DELETE FROM pick_task WHERE task_id='pick-001'`)
	check(err)
	_, err = tx.Exec(`DELETE FROM count_task`)
	check(err)
	check(tx.Commit())
	fmt.Printf("回滚 pick-001（补偿事务）：库存回到 %d 件\n", stockOf(db, 1, 1))

	resetDemo(db)
	const workers = 20
	var wg sync.WaitGroup
	var ok, short int32
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			msg, err := pickProd(db, fmt.Sprintf("wave-20261218-%02d", i+1), 1, 1, 1, false)
			check(err)
			switch msg {
			case "扣减成功":
				atomic.AddInt32(&ok, 1)
			case "库存不足":
				atomic.AddInt32(&short, 1)
			}
		}(i)
	}
	wg.Wait()
	check(db.QueryRow(`SELECT count(*) FROM count_task`).Scan(&ct))
	fmt.Printf("%d 个并发拣选（每个 1 件，共 5 件库存）：成功 %d 笔，不足 %d 笔，库存 %d 件，动碰盘点任务 %d 条\n\n",
		workers, ok, short, stockOf(db, 1, 1), ct)
}

func runDryRun(db *sql.DB) {
	fmt.Println("=== DRY_RUN=1：只判定不扣减，事务回滚 ===")
	resetDemo(db)
	fmt.Printf("初始库存：SKU 1 @ 库位 1 = %d 件\n", stockOf(db, 1, 1))
	msg, err := pickProd(db, "dry-001", 1, 1, 1, true)
	check(err)
	fmt.Printf("dry-001：%s，库存仍为 %d 件\n", msg, stockOf(db, 1, 1))
}