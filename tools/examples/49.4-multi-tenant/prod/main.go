// 49.4 多租户权限模型：生产版
// 真实组件：PostgreSQL 16.16 + pgx v5.7.2 + pgxpool
//
// 回答三个问题：
//  1. 每个请求怎么把「租户」安全地送进数据库（而不是拼 SQL、也不是让 ORM 猜）
//  2. RLS 在真实连接池里会在哪几种情况下失效，失效时的表现是什么
//  3. 这套做法的代价是多少（本地回环下的实测往返开销）
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	dsnApp = "postgres://app_tenant:apppass@127.0.0.1:15432/tenantdb?sslmode=disable"
	dsnOwn = "postgres://tenant_owner:ownerpass@127.0.0.1:15432/tenantdb?sslmode=disable"
)

// withTenant 是唯一的数据库入口：一个请求一个事务，
// 事务里第一件事就是把租户写进会话变量，且只在本事务内有效。
//
// 为什么用 set_config($1, $2, true) 而不是 fmt.Sprintf("SET LOCAL app.tenant_id='%s'")：
// 参数化之后租户 ID 不会再被当成 SQL 片段，注入面直接消失。
// 第三个参数 true == SET LOCAL：事务结束（含回滚）自动失效，不会留在池里的连接上。
func withTenant(ctx context.Context, pool *pgxpool.Pool, tenant string, fn func(context.Context, pgx.Tx) error) error {
	tx, err := pool.Begin(ctx) // 往返 ①：BEGIN
	if err != nil {
		return err
	}
	// 往返 ②：把租户固定在这个事务上
	if _, err := tx.Exec(ctx, "select set_config('app.tenant_id', $1, true)", tenant); err != nil {
		_ = tx.Rollback(ctx)
		return fmt.Errorf("设置租户上下文失败: %w", err)
	}
	if err := fn(ctx, tx); err != nil {
		_ = tx.Rollback(ctx) // 业务出错必须回滚：既撤销写，也撤销 SET LOCAL 之外的一切
		return err
	}
	return tx.Commit(ctx) // 往返 ③④ 由 fn 里的查询 + COMMIT 组成
}

type row struct {
	Tenant, ID, Owner string
	Amount            int
}

func listOrders(ctx context.Context, tx pgx.Tx) ([]row, error) {
	rs, err := tx.Query(ctx, "select tenant_id, id, owner, amount from orders order by id")
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	var out []row
	for rs.Next() {
		var r row
		if err := rs.Scan(&r.Tenant, &r.ID, &r.Owner, &r.Amount); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rs.Err()
}

func main() {
	ctx := context.Background()

	appPool, err := pgxpool.New(ctx, dsnApp)
	if err != nil {
		fmt.Println("连接失败:", err)
		os.Exit(1)
	}
	defer appPool.Close()
	if err := appPool.Ping(ctx); err != nil {
		fmt.Println("Ping 失败（先跑 bash verify.sh 建库）:", err)
		os.Exit(1)
	}

	fmt.Println("== ① 正确路径：每个请求一个事务，租户由中间件写入")
	for _, tenant := range []string{"t-001", "t-002", "t-003"} {
		err := withTenant(ctx, appPool, tenant, func(ctx context.Context, tx pgx.Tx) error {
			rows, err := listOrders(ctx, tx)
			if err != nil {
				return err
			}
			fmt.Printf("  tenant=%-6s 看到 %d 行", tenant, len(rows))
			for _, r := range rows {
				fmt.Printf("  [%s]", r.ID)
			}
			fmt.Println()
			return nil
		})
		if err != nil {
			fmt.Println("  失败:", err)
		}
	}

	fmt.Println()
	fmt.Println("== ② 失败路径 A：绕过 withTenant 直接查（漏了中间件 / 定时任务直接拿 pool）")
	var n int
	if err := appPool.QueryRow(ctx, "select count(*) from orders").Scan(&n); err != nil {
		fmt.Println("  查询报错:", err)
	} else {
		fmt.Printf("  未设 app.tenant_id，看到 %d 行（fail closed，不是全表）\n", n)
	}

	fmt.Println()
	fmt.Println("== ③ 失败路径 B：用 SET（不带 LOCAL），租户泄漏到下一个请求")
	leakPool, err := pgxpool.New(ctx, dsnApp+"&pool_max_conns=1") // 只留 1 条连接，必然复用
	if err != nil {
		fmt.Println("连接失败:", err)
		os.Exit(1)
	}
	defer leakPool.Close()

	// request#1：写法错误——SET 而不是 SET LOCAL
	tx, err := leakPool.Begin(ctx)
	if err == nil {
		_, _ = tx.Exec(ctx, "SET app.tenant_id = 't-001'")
		_ = tx.QueryRow(ctx, "select count(*) from orders").Scan(&n)
		_ = tx.Commit(ctx)
		fmt.Printf("  request#1（SET，t-001）：%d 行\n", n)
	}
	// request#2：一个没设租户的请求，恰好落到同一条连接上
	if err := leakPool.QueryRow(ctx, "select count(*) from orders").Scan(&n); err != nil {
		fmt.Println("  request#2 报错:", err)
	} else {
		fmt.Printf("  request#2（漏设租户）：%d 行 ← 上一个请求的租户还在\n", n)
	}
	// request#3：同一个池换成 SET LOCAL，事务内是对的
	tx, err = leakPool.Begin(ctx)
	if err == nil {
		_, _ = tx.Exec(ctx, "select set_config('app.tenant_id', 't-002', true)")
		_ = tx.QueryRow(ctx, "select count(*) from orders").Scan(&n)
		_ = tx.Commit(ctx)
		fmt.Printf("  request#3（SET LOCAL，t-002）：%d 行\n", n)
	}
	// request#4：LOCAL 只是覆盖，事务结束回到「事务前的会话值」，不是回到空
	if err := leakPool.QueryRow(ctx, "select count(*) from orders").Scan(&n); err != nil {
		fmt.Println("  request#4 报错:", err)
	} else {
		fmt.Printf("  request#4（漏设租户）：%d 行 ← SET LOCAL 没有清洗连接，只临时盖住\n", n)
	}
	// 只有显式清掉会话变量（或连接池归还时执行 DISCARD ALL），才回到干净状态
	_, _ = leakPool.Exec(ctx, "RESET app.tenant_id")
	_ = leakPool.QueryRow(ctx, "select count(*) from orders").Scan(&n)
	fmt.Printf("  RESET 之后（漏设租户）：%d 行\n", n)

	fmt.Println()
	fmt.Println("-- 对照：干净的连接池里只用 SET LOCAL，事务结束不留痕迹")
	cleanPool, err := pgxpool.New(ctx, dsnApp+"&pool_max_conns=1")
	if err != nil {
		fmt.Println("连接失败:", err)
		os.Exit(1)
	}
	defer cleanPool.Close()
	tx, err = cleanPool.Begin(ctx)
	if err == nil {
		_, _ = tx.Exec(ctx, "select set_config('app.tenant_id', 't-002', true)")
		_ = tx.QueryRow(ctx, "select count(*) from orders").Scan(&n)
		_ = tx.Commit(ctx)
		fmt.Printf("  request#1（SET LOCAL，t-002）：%d 行\n", n)
	}
	_ = cleanPool.QueryRow(ctx, "select count(*) from orders").Scan(&n)
	fmt.Printf("  request#2（漏设租户）：%d 行 ← 没有残留，fail closed\n", n)

	fmt.Println()
	fmt.Println("== ④ 失败路径 C：写路径——跨租户写被拒，改别人的行「静默成功 0 行」")
	err = withTenant(ctx, appPool, "t-001", func(ctx context.Context, tx pgx.Tx) error {
		// 改 t-002 的单：不报错，只是影响 0 行
		tag, err := tx.Exec(ctx, "update orders set amount = 1 where id = 'o-3'")
		if err != nil {
			return err
		}
		fmt.Printf("  UPDATE o-3（属 t-002）：影响 %d 行，err=nil\n", tag.RowsAffected())
		// 往 t-002 插一行：策略的 USING 被当作 WITH CHECK，直接报错
		_, err = tx.Exec(ctx, "insert into orders values ('t-002','o-8','u-bob',10)")
		if err != nil {
			fmt.Printf("  INSERT 到 t-002：err=%v\n", err)
			return nil // 故意吞掉，继续演示
		}
		return nil
	})
	if err != nil {
		fmt.Println("  事务失败:", err)
	}

	fmt.Println()
	fmt.Println("== ⑤ 失败路径 D：应用账号是表 owner —— owner 自己能关掉 FORCE")
	ownPool, err := pgxpool.New(ctx, dsnOwn)
	if err != nil {
		fmt.Println("连接失败:", err)
		os.Exit(1)
	}
	defer ownPool.Close()
	_, _ = ownPool.Exec(ctx, "ALTER TABLE orders NO FORCE ROW LEVEL SECURITY")
	tx, err = ownPool.Begin(ctx)
	if err == nil {
		_, _ = tx.Exec(ctx, "select set_config('app.tenant_id', 't-001', true)")
		_ = tx.QueryRow(ctx, "select count(*) from orders").Scan(&n)
		_ = tx.Commit(ctx)
		fmt.Printf("  owner + NO FORCE + 设了 t-001：%d 行 ← 策略被绕过，一次改表就失效\n", n)
	}
	_, _ = ownPool.Exec(ctx, "ALTER TABLE orders FORCE ROW LEVEL SECURITY")
	tx, err = ownPool.Begin(ctx)
	if err == nil {
		_, _ = tx.Exec(ctx, "select set_config('app.tenant_id', 't-001', true)")
		_ = tx.QueryRow(ctx, "select count(*) from orders").Scan(&n)
		_ = tx.Commit(ctx)
		fmt.Printf("  owner + FORCE + 设了 t-001：%d 行 ← 恢复约束\n", n)
	}

	fmt.Println()
	fmt.Println("== ⑥ 代价：withTenant 的 4 次往返 vs 单条查询")
	const iters = 200
	start := time.Now()
	for i := 0; i < iters; i++ {
		_ = withTenant(ctx, appPool, "t-001", func(ctx context.Context, tx pgx.Tx) error {
			var c int
			return tx.QueryRow(ctx, "select count(*) from orders").Scan(&c)
		})
	}
	withTenantCost := time.Since(start) / iters

	start = time.Now()
	for i := 0; i < iters; i++ {
		var c int
		_ = appPool.QueryRow(ctx, "select count(*) from orders").Scan(&c)
	}
	singleCost := time.Since(start) / iters

	fmt.Printf("  withTenant（BEGIN+set_config+查询+COMMIT）：%v/次\n", withTenantCost.Round(time.Microsecond))
	fmt.Printf("  裸查询（未设租户，只测往返）：%v/次\n", singleCost.Round(time.Microsecond))
	fmt.Printf("  差值：%v/次（三个额外往返，本机回环；跨可用区按 RTT 放大）\n",
		(withTenantCost - singleCost).Round(time.Microsecond))

	fmt.Println()
	fmt.Println("== ⑦ 事务不回滚的兜底：fn 返回错误时租户变量是否残留")
	err = withTenant(ctx, appPool, "t-001", func(ctx context.Context, tx pgx.Tx) error {
		return errors.New("业务错误，故意回滚")
	})
	fmt.Printf("  withTenant 返回 err=%v\n", err)
	_ = appPool.QueryRow(ctx, "select count(*) from orders").Scan(&n)
	fmt.Printf("  紧接着的裸查询：%d 行（回滚把 SET LOCAL 一起带走了）\n", n)
}
