// 生产版核心：MySQL 号段分配器（双 buffer 预取）。
// 表结构见 ../schema.sql；DSN 从环境变量 IDGEN_DSN 读入，源码不保存凭据。
// 用法：go run . -mode=once|concurrent|restart|bench|missing|lock|duplicate
package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"os"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

type segment struct{ lo, hi int64 }

type allocator struct {
	db        *sql.DB
	biz       string
	step      int64
	threshold float64

	mu        sync.Mutex
	cur       segment
	nextVal   int64
	standby   segment
	standbyOK bool
	loading   bool
	loadErr   error
	gen       uint64 // 直接换段时自增，丢弃过期的异步预取结果
	fetched   int64
}

func newAllocator(db *sql.DB, biz string, step int64, threshold float64) *allocator {
	// nextVal > cur.hi 才触发第一次取段；起始值这样写，第一个发号就是段的 lo。
	return &allocator{
		db: db, biz: biz, step: step, threshold: threshold,
		cur: segment{lo: 1, hi: 0}, nextVal: 1,
	}
}

// 关键：UPDATE 与 LAST_INSERT_ID() 必须走同一个连接——它是连接级状态。
func (a *allocator) fetch(ctx context.Context) (segment, error) {
	conn, err := a.db.Conn(ctx)
	if err != nil {
		return segment{}, err
	}
	defer conn.Close()

	res, err := conn.ExecContext(ctx,
		`UPDATE id_segment SET max_id = LAST_INSERT_ID(max_id + step) WHERE biz = ?`, a.biz)
	if err != nil {
		return segment{}, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return segment{}, err
	}
	if n == 0 {
		return segment{}, fmt.Errorf("segment not found for biz=%s", a.biz)
	}
	var maxID int64
	if err := conn.QueryRowContext(ctx, `SELECT LAST_INSERT_ID()`).Scan(&maxID); err != nil {
		return segment{}, err
	}
	atomic.AddInt64(&a.fetched, 1)
	return segment{lo: maxID - a.step + 1, hi: maxID}, nil
}

func (a *allocator) refill(ctx context.Context) error {
	s, err := a.fetch(ctx)
	if err != nil {
		return err
	}
	a.cur, a.nextVal = s, s.lo
	return nil
}

func (a *allocator) nextID(ctx context.Context) (int64, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.nextVal > a.cur.hi {
		if a.standbyOK {
			a.cur, a.nextVal, a.standbyOK = a.standby, a.standby.lo, false
		} else {
			if a.loadErr != nil {
				return 0, a.loadErr
			}
			a.gen++ // 直接取段：在途的预取结果已经过期，回来后丢弃
			if err := a.refill(ctx); err != nil {
				return 0, err
			}
		}
	}

	remain := a.cur.hi - a.nextVal + 1
	if !a.loading && !a.standbyOK && float64(remain) <= float64(a.step)*a.threshold {
		a.loading = true
		gen := a.gen
		go func(gen uint64) {
			s, err := a.fetch(context.Background())
			a.mu.Lock()
			defer a.mu.Unlock()
			a.loading = false
			if err != nil {
				a.loadErr = err
				return
			}
			if gen != a.gen { // 主路径已经换过段，这个备用段会重号，直接丢弃
				return
			}
			a.standby, a.standbyOK = s, true
		}(gen)
	}

	id := a.nextVal
	a.nextVal++
	return id, nil
}

func mustDB(dsn string, single bool) *sql.DB {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		panic(err)
	}
	if single {
		db.SetMaxOpenConns(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		panic(err)
	}
	return db
}

func main() {
	mode := flag.String("mode", "once", "once|concurrent|restart|bench|missing|lock|duplicate")
	biz := flag.String("biz", "order-once", "biz tag in id_segment")
	step := flag.Int64("step", 10, "segment size")
	threshold := flag.Float64("threshold", 0.2, "prefetch threshold")
	workers := flag.Int("workers", 8, "concurrent workers")
	per := flag.Int("per", 1000, "ids per worker")
	n := flag.Int("n", 2000, "ids in bench mode")
	flag.Parse()

	// 只从环境变量读 DSN，避免把口令写进命令行历史或源码。
	dsn := os.Getenv("IDGEN_DSN")
	if dsn == "" {
		fmt.Println("FATAL: set IDGEN_DSN env, e.g. user:pass@tcp(127.0.0.1:3306)/luban4424")
		return
	}

	ctx := context.Background()
	switch *mode {
	case "once":
		db := mustDB(dsn, false)
		a := newAllocator(db, *biz, *step, *threshold)
		got := make([]int64, 0, 9)
		for i := 0; i < 9; i++ {
			id, err := a.nextID(ctx)
			if err != nil {
				fmt.Println("FATAL:", err)
				return
			}
			got = append(got, id)
		}
		fmt.Printf("mode=once biz=%s step=%d ids=%v\n", *biz, *step, got)
		fmt.Printf("取号次数=%d（第 9 个时余量 20%%，后台预取下一段）\n", atomic.LoadInt64(&a.fetched))
		// 等后台预取落定再打印，避免把「还没写完」误读成「没预取」。
		deadline := time.Now().Add(2 * time.Second)
		for {
			a.mu.Lock()
			ready, lo, hi := a.standbyOK, a.cur.lo, a.cur.hi
			a.mu.Unlock()
			if ready || time.Now().After(deadline) {
				fmt.Printf("当前段=[%d,%d] 备用段已就绪=%v\n", lo, hi, ready)
				break
			}
			time.Sleep(10 * time.Millisecond)
		}

	case "restart":
		db := mustDB(dsn, false)
		a := newAllocator(db, *biz, *step, 0) // 关预取，专看重启浪费
		first := make([]int64, 0, 5)
		for i := 0; i < 5; i++ {
			id, err := a.nextID(ctx)
			if err != nil {
				fmt.Println("FATAL:", err)
				return
			}
			first = append(first, id)
		}
		fmt.Printf("第一次进程 biz=%s 发出=%v 取号次数=%d\n", *biz, first, atomic.LoadInt64(&a.fetched))
		// 模拟进程退出：a 被丢弃，库里 max_id 留在 10，本地剩下的 6..10 作废。
		a2 := newAllocator(db, *biz, *step, 0)
		second := make([]int64, 0, 5)
		for i := 0; i < 5; i++ {
			id, err := a2.nextID(ctx)
			if err != nil {
				fmt.Println("FATAL:", err)
				return
			}
			second = append(second, id)
		}
		var maxID int64
		_ = db.QueryRowContext(ctx, `SELECT max_id FROM id_segment WHERE biz=?`, *biz).Scan(&maxID)
		fmt.Printf("重启后进程    发出=%v 取号次数=%d 库里 max_id=%d  浪费区间=[%d,%d]\n",
			second, atomic.LoadInt64(&a2.fetched), maxID, first[len(first)-1]+1, *step)

	case "concurrent":
		db := mustDB(dsn, false)
		a := newAllocator(db, *biz, *step, *threshold)
		all := make([][]int64, *workers)
		var wg sync.WaitGroup
		errs := make(chan error, *workers)
		start := time.Now()
		for w := 0; w < *workers; w++ {
			wg.Add(1)
			go func(w int) {
				defer wg.Done()
				for i := 0; i < *per; i++ {
					id, err := a.nextID(ctx)
					if err != nil {
						errs <- err
						return
					}
					all[w] = append(all[w], id)
				}
			}(w)
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			fmt.Println("FATAL:", err)
			return
		}
		elapsed := time.Since(start)
		seen := map[int64]bool{}
		dup, mono := 0, true
		flat := []int64{}
		for _, ids := range all {
			for i, id := range ids {
				if seen[id] {
					dup++
				}
				seen[id] = true
				if i > 0 && ids[i] <= ids[i-1] {
					mono = false
				}
				flat = append(flat, id)
			}
		}
		sort.Slice(flat, func(i, j int) bool { return flat[i] < flat[j] })
		fmt.Printf("并发 workers=%d per=%d 总数=%d 唯一=%d 重复=%d 各 worker 单调递增=%v\n",
			*workers, *per, len(flat), len(seen), dup, mono)
		fmt.Printf("耗时=%s 吞吐≈%.0f ID/s 取号次数=%d 区间=[%d,%d]\n",
			elapsed, float64(len(flat))/elapsed.Seconds(), atomic.LoadInt64(&a.fetched), flat[0], flat[len(flat)-1])

	case "bench":
		db := mustDB(dsn, false)
		// A：每发一个 ID 都 UPDATE 一次数据库（step=1）。
		a1 := newAllocator(db, *biz+"-step1", 1, 0)
		t0 := time.Now()
		for i := 0; i < *n; i++ {
			if _, err := a1.nextID(ctx); err != nil {
				fmt.Println("FATAL:", err)
				return
			}
		}
		d1 := time.Since(t0)
		// B：一次取 1000 个，本地发 n 个。
		a2 := newAllocator(db, *biz+"-step1000", 1000, 0)
		t0 = time.Now()
		for i := 0; i < *n; i++ {
			if _, err := a2.nextID(ctx); err != nil {
				fmt.Println("FATAL:", err)
				return
			}
		}
		d2 := time.Since(t0)
		fmt.Printf("n=%d 每 ID 一次 UPDATE: %s（取号 %d 次）\n", *n, d1, atomic.LoadInt64(&a1.fetched))
		fmt.Printf("n=%d 号段 1000 一次:   %s（取号 %d 次）加速 %.1f 倍\n",
			*n, d2, atomic.LoadInt64(&a2.fetched), float64(d1)/float64(d2))

	case "missing":
		db := mustDB(dsn, false)
		a := newAllocator(db, *biz, *step, 0)
		_, err := a.nextID(ctx)
		fmt.Printf("mode=missing biz=%s err=%v\n", *biz, err)

	case "lock":
		// 先在同一个连接上把 innodb_lock_wait_timeout 设为 1 秒。
		db := mustDB(dsn, true)
		conn, err := db.Conn(ctx)
		if err != nil {
			fmt.Println("FATAL:", err)
			return
		}
		if _, err := conn.ExecContext(ctx, `SET SESSION innodb_lock_wait_timeout=1`); err != nil {
			fmt.Println("FATAL:", err)
			return
		}
		// 必须把连接还回池：池里只有这一条，不还会让下面的取号永远等连接。
		_ = conn.Close()
		a := newAllocator(db, *biz, *step, 0)
		_, err = a.nextID(ctx)
		fmt.Printf("mode=lock biz=%s err=%v\n", *biz, err)

	case "duplicate":
		// 故意注入一次错误运维：把 max_id 回滚到旧值，再发同一批 ID。
		db := mustDB(dsn, false)
		runID := fmt.Sprintf("dup-%d", time.Now().UnixNano())
		a := newAllocator(db, *biz, *step, 0)
		id1, err := a.nextID(ctx)
		if err != nil {
			fmt.Println("FATAL:", err)
			return
		}
		if _, err := db.ExecContext(ctx, `INSERT INTO t_order_4424(run_id,id) VALUES(?,?)`, runID, id1); err != nil {
			fmt.Println("FATAL:", err)
			return
		}
		fmt.Printf("第一次写入 run=%s id=%d 成功\n", runID, id1)
		if _, err := db.ExecContext(ctx, `UPDATE id_segment SET max_id=? WHERE biz=?`, 0, *biz); err != nil {
			fmt.Println("FATAL:", err)
			return
		}
		fmt.Println("人为把 max_id 改回 0（模拟错误回滚/配置丢失）")
		a2 := newAllocator(db, *biz, *step, 0)
		id2, err := a2.nextID(ctx)
		if err != nil {
			fmt.Println("FATAL:", err)
			return
		}
		_, err = db.ExecContext(ctx, `INSERT INTO t_order_4424(run_id,id) VALUES(?,?)`, runID, id2)
		fmt.Printf("第二次发出 id=%d，写入结果 err=%v\n", id2, err)

	default:
		fmt.Println("unknown mode:", *mode)
	}
}

