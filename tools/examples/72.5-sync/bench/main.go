package main

// 生产版采样器：连真实 PostgreSQL 流复制，量四件事
//
//	-mode latency    单行事务的提交延迟（异步 / on / remote_apply 各跑一遍）
//	-mode writerlog  写主库（本地连接），把 (id, 提交时刻) 追加到共享文件
//	-mode readlog    在副本本地每 2ms 轮询，把"第一次看见某条写"的时刻记到共享文件
//	-mode selfryw    在副本所在区写主区、写完立刻读本地副本（量"写后读"到底等多久）
//	-mode read       点查 / count 的延迟（本地 vs 跨区）
import (
	"bufio"
	"database/sql"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"sort"
	"time"

	_ "github.com/lib/pq"
)

type durs []time.Duration

func (d durs) Len() int           { return len(d) }
func (d durs) Less(i, j int) bool { return d[i] < d[j] }
func (d durs) Swap(i, j int)      { d[i], d[j] = d[j], d[i] }

func (d durs) pct(p float64) time.Duration {
	if len(d) == 0 {
		return 0
	}
	i := int(float64(len(d)) * p / 100)
	if i >= len(d) {
		i = len(d) - 1
	}
	return d[i]
}

func ms(d time.Duration) float64 { return float64(d) / 1e6 }

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "ERR:", err)
		os.Exit(1)
	}
}

func open(dsn string) *sql.DB {
	db, err := sql.Open("postgres", dsn)
	must(err)
	must(db.Ping())
	return db
}

func main() {
	mode := flag.String("mode", "latency", "latency|writerlog|readlog|selfryw|read")
	n := flag.Int("n", 300, "次数")
	gap := flag.Duration("gap", 10*time.Millisecond, "两次写之间的间隔")
	dsn := flag.String("dsn", "host=/run/postgresql user=postgres dbname=postgres sslmode=disable", "主库或副本 DSN")
	file := flag.String("file", "/tmp/share/lsn.txt", "与另一侧交换数据的文件")
	replica := flag.String("replica", "host=/run/postgresql user=postgres dbname=postgres sslmode=disable", "副本 DSN（selfryw 用）")
	flag.Parse()

	db := open(*dsn)
	defer db.Close()

	switch *mode {
	case "latency":
		var ds durs
		for i := 0; i < *n; i++ {
			t0 := time.Now()
			_, err := db.Exec(`INSERT INTO t_lat(v) VALUES($1)`, i)
			must(err)
			ds = append(ds, time.Since(t0))
			time.Sleep(2 * time.Millisecond)
		}
		sort.Sort(ds)
		fmt.Printf("mode=latency n=%d p50=%.2fms p95=%.2fms p99=%.2fms max=%.2fms\n",
			*n, ms(ds.pct(50)), ms(ds.pct(95)), ms(ds.pct(99)), ms(ds[len(ds)-1]))

	case "writerlog":
		// 写侧在主区本地：提交时刻取数据库的 clock_timestamp()，与副本侧同一时钟
		f, err := os.Create(*file)
		must(err)
		w := bufio.NewWriter(f)
		for i := 1; i <= *n; i++ {
			t0 := time.Now()
			var ts time.Time
			must(db.QueryRow(`INSERT INTO t_stale(id) VALUES($1) RETURNING clock_timestamp()`, i).Scan(&ts))
			fmt.Fprintf(w, "%d %d\n", i, ts.UnixNano())
			w.Flush()
			if d := *gap - time.Since(t0); d > 0 {
				time.Sleep(d)
			}
		}
		f.Close()

	case "readlog":
		// 读侧在副本本地：每 2ms 看一次"现在最大可见 id 是多少"，第一次看见即记时刻
		f, err := os.Create(*file)
		must(err)
		w := bufio.NewWriter(f)
		last := 0
		for last < *n {
			var maxID int
			var now time.Time
			must(db.QueryRow(`SELECT coalesce(max(id),0), clock_timestamp() FROM t_stale`).Scan(&maxID, &now))
			if maxID > last {
				for id := last + 1; id <= maxID && id <= *n; id++ {
					fmt.Fprintf(w, "%d %d\n", id, now.UnixNano())
				}
				w.Flush()
				last = maxID
			}
			time.Sleep(2 * time.Millisecond)
		}
		f.Close()

	case "selfryw":
		// 一个客户端在 B 区：写走 A 区主库（跨区），写完后立刻读 B 区本地副本。
		// 量两件事：①从提交到副本可读 ②从收到写 ACK 到副本可读（<=0 说明 ACK 时已经可读）
		rep := open(*replica)
		defer rep.Close()
		var vis, vsAck, acks durs
		for i := 1; i <= *n; i++ {
			var ts time.Time
			must(db.QueryRow(`INSERT INTO t_ryw(id) VALUES($1) RETURNING clock_timestamp()`, i).Scan(&ts))
			ack := time.Now()
			for {
				var c int
				must(rep.QueryRow(`SELECT count(*) FROM t_ryw WHERE id=$1`, i).Scan(&c))
				if c > 0 {
					break
				}
				time.Sleep(2 * time.Millisecond)
			}
			now := time.Now()
			acks = append(acks, ack.Sub(ts))    // 语句到达服务端 -> 收到响应（≈回程）
			vis = append(vis, now.Sub(ts))      // 提交 -> 副本可读
			vsAck = append(vsAck, now.Sub(ack)) // 收到响应 -> 副本可读
			time.Sleep(*gap)
		}
		sort.Sort(vis)
		sort.Sort(vsAck)
		sort.Sort(acks)
		fmt.Printf("mode=selfryw n=%d 写往返(ACK) p50=%.1fms | 提交->可读 p50=%.1fms p95=%.1fms | ACK->可读 p50=%.1fms p95=%.1fms\n",
			*n, ms(acks.pct(50)), ms(vis.pct(50)), ms(vis.pct(95)), ms(vsAck.pct(50)), ms(vsAck.pct(95)))

	case "read":
		var point, count durs
		r := rand.New(rand.NewSource(7))
		for i := 0; i < *n; i++ {
			id := r.Intn(1000) + 1
			t0 := time.Now()
			var v string
			must(db.QueryRow(`SELECT v FROM t_point WHERE id=$1`, id).Scan(&v))
			point = append(point, time.Since(t0))
		}
		for i := 0; i < 10; i++ {
			t0 := time.Now()
			var c int64
			must(db.QueryRow(`SELECT count(*) FROM t_big`).Scan(&c))
			count = append(count, time.Since(t0))
		}
		sort.Sort(point)
		sort.Sort(count)
		fmt.Printf("point n=%d p50=%.2fms p95=%.2fms | count(*) n=10 p50=%.1fms p95=%.1fms\n",
			*n, ms(point.pct(50)), ms(point.pct(95)), ms(count.pct(50)), ms(count.pct(95)))
	}
}
