// 75.1 生产版：用 PostgreSQL 16 做补货计划（库存位置口径 + 行锁 + 可退开关）
//
// 子命令：
//
//	setup            建表并灌入需求 / 库存 / 策略（需求曲线与原理版同一颗种子 42）
//	points           用 SQL 算均值、标准差、安全库存、再订货点，与原理版对拍
//	reset            清空采购单 / 在途 / 日志，恢复初始库存与开关
//	naive <天数>     旧逻辑：只看现存量（忽略在途与已分配）
//	plan <天数> [--dry-run]  正确逻辑：库存位置 = 在手 + 在途 − 已分配
//	race <naive|lock>        两个补货 worker 并发：无锁重复下单 vs 行锁串行化
//	switch <on|off>  补货总开关（可退）
//	summary          打印采购单与补货日志汇总
package main

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const schema = `
DROP TABLE IF EXISTS purchase_order, replenish_log, inbound, stock, policy, demand_daily, replenish_switch;

CREATE TABLE demand_daily (
  sku text NOT NULL,
  day int NOT NULL,
  qty double precision NOT NULL,
  PRIMARY KEY (sku, day)
);

CREATE TABLE policy (
  sku text PRIMARY KEY,
  z double precision NOT NULL,
  lead_time int NOT NULL,
  order_qty double precision NOT NULL
);

CREATE TABLE stock (
  sku text PRIMARY KEY,
  on_hand double precision NOT NULL,
  allocated double precision NOT NULL DEFAULT 0
);

CREATE TABLE inbound (
  id bigserial PRIMARY KEY,
  sku text NOT NULL,
  qty double precision NOT NULL,
  status text NOT NULL DEFAULT 'in_transit'
);

CREATE TABLE purchase_order (
  id bigserial PRIMARY KEY,
  sku text NOT NULL,
  qty double precision NOT NULL,
  run_no int NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE replenish_log (
  id bigserial PRIMARY KEY,
  run_no int NOT NULL,
  sku text NOT NULL,
  ip double precision,
  reorder_point double precision,
  action text NOT NULL,
  qty double precision
);

CREATE TABLE replenish_switch (
  name text PRIMARY KEY,
  enabled boolean NOT NULL
);
`

var skus = []string{"SKU-A", "SKU-B"}

// demand 与原理版 main.go 里的 demand 完全相同：日均 100，周末 ×1.3，噪声 σ=12。
func demand(n int, seed int64) []float64 {
	r := rand.New(rand.NewSource(seed))
	d := make([]float64, n)
	for i := range d {
		w := 1.0
		if i%7 >= 5 {
			w = 1.3
		}
		d[i] = 100*w + r.NormFloat64()*12
	}
	return d
}

func setup(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, schema); err != nil {
		return err
	}
	for _, sku := range skus {
		d := demand(365, 42) // 两个 SKU 共用同一段需求，差异只在库存状态
		b := &pgx.Batch{}
		for i, v := range d {
			b.Queue("INSERT INTO demand_daily(sku, day, qty) VALUES($1, $2, $3)", sku, i, v)
		}
		if err := pool.SendBatch(ctx, b).Close(); err != nil {
			return err
		}
		if _, err := pool.Exec(ctx, "INSERT INTO policy(sku, z, lead_time, order_qty) VALUES($1, 1.65, 14, 700)", sku); err != nil {
			return err
		}
	}
	// SKU-A 有 1600 件在手；SKU-B 有 2000 件在手，但其中 500 件已被订单占用（已分配）。
	if _, err := pool.Exec(ctx, `INSERT INTO stock(sku, on_hand, allocated) VALUES ('SKU-A', 1600, 0), ('SKU-B', 2000, 500)`); err != nil {
		return err
	}
	if _, err := pool.Exec(ctx, `INSERT INTO replenish_switch(name, enabled) VALUES ('replenish', true)`); err != nil {
		return err
	}
	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM demand_daily").Scan(&n); err != nil {
		return err
	}
	var ver string
	if err := pool.QueryRow(ctx, "SHOW server_version").Scan(&ver); err != nil {
		return err
	}
	fmt.Printf("setup 完成：PostgreSQL %s；demand_daily %d 行（2 个 SKU × 365 天），policy 2 行，stock 2 行，switch 1 行\n", ver, n)
	return nil
}

// querier 让同一段查询既能走连接池，也能走事务（行锁版本要在事务里查）。
type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type stats struct {
	sku      string
	mean, sd float64
	ss, s    float64
	s7, s14  float64
}

// reorderPoint 用 SQL 把公式算出来：只用前 200 天（day 0..199）估均值与标准差，
// 与原理版 meanD/sdD 的口径一致；安全库存 = z × σ × √LT，再订货点 s = 均值 × LT + SS。
func reorderPoint(ctx context.Context, q querier, sku string) (stats, error) {
	var st stats
	st.sku = sku
	err := q.QueryRow(ctx, `
		WITH d AS (
			SELECT AVG(qty) AS mean, STDDEV_POP(qty) AS sd
			FROM demand_daily
			WHERE sku = $1 AND day <= 199
		)
		SELECT d.mean, d.sd,
		       p.z * d.sd * sqrt(p.lead_time),
		       d.mean * p.lead_time + p.z * d.sd * sqrt(p.lead_time),
		       d.mean * (7 + p.lead_time) + p.z * d.sd * sqrt(7 + p.lead_time),
		       d.mean * (14 + p.lead_time) + p.z * d.sd * sqrt(14 + p.lead_time)
		FROM d CROSS JOIN policy p
		WHERE p.sku = $1`, sku).Scan(&st.mean, &st.sd, &st.ss, &st.s, &st.s7, &st.s14)
	return st, err
}

type position struct {
	sku                          string
	onHand, inTransit, allocated float64
	ip                           float64
}

// inventoryPosition 是本节唯一的口径：库存位置 = 在手 + 在途 − 已分配。
func inventoryPosition(ctx context.Context, q querier, sku string) (position, error) {
	var p position
	p.sku = sku
	err := q.QueryRow(ctx, `
		SELECT s.sku, s.on_hand,
		       COALESCE((SELECT SUM(i.qty) FROM inbound i WHERE i.sku = s.sku AND i.status = 'in_transit'), 0),
		       s.allocated,
		       s.on_hand
		         + COALESCE((SELECT SUM(i.qty) FROM inbound i WHERE i.sku = s.sku AND i.status = 'in_transit'), 0)
		         - s.allocated
		FROM stock s WHERE s.sku = $1`, sku).Scan(&p.sku, &p.onHand, &p.inTransit, &p.allocated, &p.ip)
	return p, err
}

func orderQty(ctx context.Context, q querier, sku string) (float64, error) {
	var qty float64
	err := q.QueryRow(ctx, "SELECT order_qty FROM policy WHERE sku = $1", sku).Scan(&qty)
	return qty, err
}

func cmdPoints(ctx context.Context, pool *pgxpool.Pool) error {
	for _, sku := range skus {
		st, err := reorderPoint(ctx, pool, sku)
		if err != nil {
			return err
		}
		fmt.Printf("%s：均值 %.1f 件/天，标准差 %.1f 件/天，安全库存 %.1f 件，s=%.0f（S(7)=%.0f，S(14)=%.0f）\n",
			sku, st.mean, st.sd, st.ss, st.s, st.s7, st.s14)
	}
	return nil
}

func cmdReset(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, `
		TRUNCATE purchase_order, replenish_log, inbound RESTART IDENTITY;
		UPDATE stock SET on_hand = 1600, allocated = 0 WHERE sku = 'SKU-A';
		UPDATE stock SET on_hand = 2000, allocated = 500 WHERE sku = 'SKU-B';
		UPDATE replenish_switch SET enabled = true WHERE name = 'replenish';`)
	if err != nil {
		return err
	}
	fmt.Println("reset：清空采购单 / 在途 / 日志；库存恢复为 SKU-A 1600/0、SKU-B 2000/500；补货开关=on")
	return nil
}

// cmdNaive 是旧逻辑：只看现存量 on_hand，不看在途，也不减已分配。
func cmdNaive(ctx context.Context, pool *pgxpool.Pool, day int) error {
	for _, sku := range skus {
		st, err := reorderPoint(ctx, pool, sku)
		if err != nil {
			return err
		}
		p, err := inventoryPosition(ctx, pool, sku)
		if err != nil {
			return err
		}
		qty, err := orderQty(ctx, pool, sku)
		if err != nil {
			return err
		}
		if p.onHand <= st.s {
			if _, err := pool.Exec(ctx, "INSERT INTO purchase_order(sku, qty, run_no) VALUES($1, $2, $3)", sku, qty, day); err != nil {
				return err
			}
			fmt.Printf("[旧逻辑 第 %d 天] %s 现存量 %.0f <= s %.0f → 下单 %.0f 件（没看在途 %.0f、已分配 %.0f）\n",
				day, sku, p.onHand, st.s, qty, p.inTransit, p.allocated)
		} else {
			fmt.Printf("[旧逻辑 第 %d 天] %s 现存量 %.0f > s %.0f → 不下单（没看在途 %.0f、已分配 %.0f）\n",
				day, sku, p.onHand, st.s, p.inTransit, p.allocated)
		}
	}
	return nil
}

// cmdPlan 是正确逻辑：用库存位置判断；开关关闭或 --dry-run 时只写建议，不落采购单。
func cmdPlan(ctx context.Context, pool *pgxpool.Pool, day int, dryRun bool) error {
	var enabled bool
	if err := pool.QueryRow(ctx, "SELECT enabled FROM replenish_switch WHERE name = 'replenish'").Scan(&enabled); err != nil {
		return err
	}
	mode := "正常"
	switch {
	case !enabled:
		mode = "补货开关关闭，仅写建议"
	case dryRun:
		mode = "dry-run，仅写建议"
	}
	fmt.Printf("计划第 %d 天（%s）\n", day, mode)
	for _, sku := range skus {
		st, err := reorderPoint(ctx, pool, sku)
		if err != nil {
			return err
		}
		p, err := inventoryPosition(ctx, pool, sku)
		if err != nil {
			return err
		}
		qty, err := orderQty(ctx, pool, sku)
		if err != nil {
			return err
		}
		if p.ip <= st.s {
			if enabled && !dryRun {
				tx, err := pool.Begin(ctx)
				if err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, "INSERT INTO purchase_order(sku, qty, run_no) VALUES($1, $2, $3)", sku, qty, day); err != nil {
					tx.Rollback(ctx)
					return err
				}
				// 采购单一下，这批货就进入在途：库存位置立刻加上它，第二天不会重复下单。
				if _, err := tx.Exec(ctx, "INSERT INTO inbound(sku, qty, status) VALUES($1, $2, 'in_transit')", sku, qty); err != nil {
					tx.Rollback(ctx)
					return err
				}
				if _, err := tx.Exec(ctx, "INSERT INTO replenish_log(run_no, sku, ip, reorder_point, action, qty) VALUES($1, $2, $3, $4, 'order', $5)",
					day, sku, p.ip, st.s, qty); err != nil {
					tx.Rollback(ctx)
					return err
				}
				if err := tx.Commit(ctx); err != nil {
					return err
				}
				fmt.Printf("  %s 在手 %.0f + 在途 %.0f − 已分配 %.0f = 库存位置 %.0f <= s %.0f → 下单 %.0f 件\n",
					sku, p.onHand, p.inTransit, p.allocated, p.ip, st.s, qty)
			} else {
				if _, err := pool.Exec(ctx, "INSERT INTO replenish_log(run_no, sku, ip, reorder_point, action, qty) VALUES($1, $2, $3, $4, 'suggest', $5)",
					day, sku, p.ip, st.s, qty); err != nil {
					return err
				}
				fmt.Printf("  %s 在手 %.0f + 在途 %.0f − 已分配 %.0f = 库存位置 %.0f <= s %.0f → 建议补 %.0f 件（不落采购单）\n",
					sku, p.onHand, p.inTransit, p.allocated, p.ip, st.s, qty)
			}
		} else {
			if _, err := pool.Exec(ctx, "INSERT INTO replenish_log(run_no, sku, ip, reorder_point, action, qty) VALUES($1, $2, $3, $4, 'skip', 0)",
				day, sku, p.ip, st.s); err != nil {
				return err
			}
			fmt.Printf("  %s 在手 %.0f + 在途 %.0f − 已分配 %.0f = 库存位置 %.0f > s %.0f → 跳过\n",
				sku, p.onHand, p.inTransit, p.allocated, p.ip, st.s)
		}
	}
	return nil
}

// cmdRace 让两个补货 worker 同时给 SKU-A 补货：
//   - naive：先查库存位置，sleep 150ms（模拟算交期 / 调供应商接口），再判断并写单——先查后写；
//   - lock ：在事务里先对 stock 行 SELECT ... FOR UPDATE，再查、再写——第二个 worker 会等锁，
//     拿到锁后用新快照重查，看到第一张采购单带来的在途，不再重复下单。
func cmdRace(ctx context.Context, pool *pgxpool.Pool, mode string) error {
	const sku = "SKU-A"
	var wg sync.WaitGroup
	start := make(chan struct{})
	readDone := make(chan struct{}, 2)
	release := make(chan struct{})
	out := make(chan string, 2)

	for w := 1; w <= 2; w++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			<-start
			tx, err := pool.Begin(ctx)
			if err != nil {
				out <- fmt.Sprintf("worker %d: begin 失败：%v", worker, err)
				return
			}
			defer tx.Rollback(ctx)
			if mode == "lock" {
				if _, err := tx.Exec(ctx, "SELECT 1 FROM stock WHERE sku = $1 FOR UPDATE", sku); err != nil {
					out <- fmt.Sprintf("worker %d: 加锁失败：%v", worker, err)
					return
				}
			}
			p, err := inventoryPosition(ctx, tx, sku)
			if err != nil {
				out <- fmt.Sprintf("worker %d: 查库存位置失败：%v", worker, err)
				return
			}
			st, err := reorderPoint(ctx, tx, sku)
			if err != nil {
				out <- fmt.Sprintf("worker %d: 查再订货点失败：%v", worker, err)
				return
			}
			if mode != "lock" {
				// 让两个 worker 都先读到同一个旧库存位置，再往下写：把竞态窗口固定住
				readDone <- struct{}{}
				<-release
			}
			time.Sleep(150 * time.Millisecond) // 模拟算交期 / 拼单 / 调供应商接口
			if p.ip <= st.s {
				if _, err := tx.Exec(ctx, "INSERT INTO purchase_order(sku, qty, run_no) VALUES($1, $2, 1)", sku, 700); err != nil {
					out <- fmt.Sprintf("worker %d: 写采购单失败：%v", worker, err)
					return
				}
				if _, err := tx.Exec(ctx, "INSERT INTO inbound(sku, qty, status) VALUES($1, $2, 'in_transit')", sku, 700); err != nil {
					out <- fmt.Sprintf("worker %d: 写在途失败：%v", worker, err)
					return
				}
				if err := tx.Commit(ctx); err != nil {
					out <- fmt.Sprintf("worker %d: commit 失败：%v", worker, err)
					return
				}
				out <- fmt.Sprintf("worker %d: 库存位置 %.0f <= s %.0f → 下单 700 件", worker, p.ip, st.s)
			} else {
				if err := tx.Commit(ctx); err != nil {
					out <- fmt.Sprintf("worker %d: commit 失败：%v", worker, err)
					return
				}
				out <- fmt.Sprintf("worker %d: 库存位置 %.0f > s %.0f → 跳过", worker, p.ip, st.s)
			}
		}(w)
	}
	close(start)
	if mode != "lock" {
		<-readDone
		<-readDone
		close(release)
	}
	wg.Wait()
	close(out)
	for line := range out {
		fmt.Println(" ", line)
	}
	return nil
}

func cmdSwitch(ctx context.Context, pool *pgxpool.Pool, state string) error {
	enabled := state == "on"
	if _, err := pool.Exec(ctx, "UPDATE replenish_switch SET enabled = $1 WHERE name = 'replenish'", enabled); err != nil {
		return err
	}
	var now bool
	if err := pool.QueryRow(ctx, "SELECT enabled FROM replenish_switch WHERE name = 'replenish'").Scan(&now); err != nil {
		return err
	}
	fmt.Printf("补货开关 replenish.enabled = %v\n", now)
	return nil
}

func cmdSummary(ctx context.Context, pool *pgxpool.Pool) error {
	rows, err := pool.Query(ctx, "SELECT sku, count(*), COALESCE(SUM(qty), 0) FROM purchase_order GROUP BY sku ORDER BY sku")
	if err != nil {
		return err
	}
	defer rows.Close()
	fmt.Println("采购单汇总：")
	totalOrders, totalQty := 0, 0.0
	for rows.Next() {
		var sku string
		var n int
		var qty float64
		if err := rows.Scan(&sku, &n, &qty); err != nil {
			return err
		}
		totalOrders += n
		totalQty += qty
		fmt.Printf("  %s：%d 张 / %.0f 件\n", sku, n, qty)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	fmt.Printf("  合计：%d 张 / %.0f 件\n", totalOrders, totalQty)

	var logN, orderN, suggestN, skipN int
	if err := pool.QueryRow(ctx, `
		SELECT count(*),
		       count(*) FILTER (WHERE action = 'order'),
		       count(*) FILTER (WHERE action = 'suggest'),
		       count(*) FILTER (WHERE action = 'skip')
		FROM replenish_log`).Scan(&logN, &orderN, &suggestN, &skipN); err != nil {
		return err
	}
	fmt.Printf("补货日志：共 %d 条（order %d / suggest %d / skip %d）\n", logN, orderN, suggestN, skipN)
	return nil
}

func usage() {
	fmt.Fprintln(os.Stderr, "用法：go run . <setup|points|reset|naive <day>|plan <day> [--dry-run]|race <naive|lock>|switch <on|off>|summary>")
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "连接串错误：", err)
		os.Exit(1)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "连不上 PostgreSQL：", err)
		os.Exit(1)
	}

	switch cmd := os.Args[1]; cmd {
	case "setup":
		err = setup(ctx, pool)
	case "points":
		err = cmdPoints(ctx, pool)
	case "reset":
		err = cmdReset(ctx, pool)
	case "naive":
		if len(os.Args) < 3 {
			err = fmt.Errorf("naive 需要天数")
		} else {
			var day int
			day, err = strconv.Atoi(os.Args[2])
			if err == nil {
				err = cmdNaive(ctx, pool, day)
			}
		}
	case "plan":
		if len(os.Args) < 3 {
			err = fmt.Errorf("plan 需要天数")
		} else {
			var day int
			day, err = strconv.Atoi(os.Args[2])
			if err == nil {
				dry := len(os.Args) > 3 && os.Args[3] == "--dry-run"
				err = cmdPlan(ctx, pool, day, dry)
			}
		}
	case "race":
		mode := "naive"
		if len(os.Args) > 2 {
			mode = os.Args[2]
		}
		err = cmdRace(ctx, pool, mode)
	case "switch":
		if len(os.Args) < 3 {
			err = fmt.Errorf("switch 需要 on 或 off")
		} else {
			err = cmdSwitch(ctx, pool, os.Args[2])
		}
	case "summary":
		err = cmdSummary(ctx, pool)
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误：", err)
		os.Exit(1)
	}
}
