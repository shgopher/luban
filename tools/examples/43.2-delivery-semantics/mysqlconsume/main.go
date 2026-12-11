// 生产版二：at-least-once + 幂等写 —— 把"恰好一次"落到 MySQL。
//
// 消费端始终是至少一次（处理完再提交位点），区别只在写入：
//
//	-dedup=true   业务表带唯一键，重复消息用 INSERT IGNORE 吃掉 → 效果一次
//	-dedup=false  表上没有唯一键，重复消息就是两行       → 效果两次
//
// -crash 在处理完一批、提交位点之前 exit(137)，模拟进程被杀。
package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"os"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/twmb/franz-go/pkg/kgo"
)

func main() {
	bs := flag.String("bs", "127.0.0.1:19093", "bootstrap servers")
	topic := flag.String("topic", "", "topic")
	group := flag.String("group", "g-mysql", "consumer group")
	n := flag.Int("n", 20, "how many records to read")
	dsn := flag.String("dsn", "root:luban432@tcp(127.0.0.1:13317)/luban432?parseTime=true", "mysql dsn")
	dedup := flag.Bool("dedup", true, "unique key on event_id")
	crash := flag.Bool("crash", false, "exit after writing, before committing offsets")
	commitFirst := flag.Bool("commitfirst", false, "commit offsets before writing (at-most-once)")
	flag.Parse()

	ctx := context.Background()
	db, err := sql.Open("mysql", *dsn)
	must(err)
	defer db.Close()
	must(db.Ping())

	table, insert := "pay_event", "INSERT IGNORE INTO pay_event(event_id, amount) VALUES (?, 100)"
	if !*dedup {
		table, insert = "pay_event_naive", "INSERT INTO pay_event_naive(event_id, amount) VALUES (?, 100)"
	}

	cl, err := kgo.NewClient(
		kgo.SeedBrokers(*bs),
		kgo.ConsumeTopics(*topic),
		kgo.ConsumerGroup(*group),
		kgo.DisableAutoCommit(), // 至少一次的前提：处理完再提交
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
		kgo.SessionTimeout(6*time.Second), kgo.HeartbeatInterval(time.Second),
	)
	must(err)
	defer cl.Close()

	done := 0
	for done < *n {
		cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		fs := cl.PollFetches(cctx)
		cancel()
		if errs := fs.Errors(); len(errs) > 0 {
			must(errs[0].Err)
		}
		recs := fs.Records()
		if len(recs) == 0 {
			break
		}
		if *commitFirst {
			// at-most-once：先把位点推过去，再干活。此刻崩溃 = 这批消息永久丢失。
			must(cl.CommitRecords(ctx, recs...))
			if *crash {
				fmt.Printf("位点已提交到 %d，业务还没写就 exit 137\n", len(recs))
				os.Exit(137)
			}
		}
		for _, r := range recs {
			// 副作用：业务写库。重复消息能不能被吃掉，全看这张表有没有唯一键。
			if _, err := db.Exec(insert, string(r.Key)); err != nil {
				fmt.Fprintf(os.Stderr, "写入 %s 失败：%v\n", r.Key, err)
			}
		}
		if *crash {
			fmt.Printf("写完 %d 行，位点还没提交就 exit 137\n", len(recs))
			os.Exit(137)
		}
		if !*commitFirst {
			must(cl.CommitRecords(ctx, recs...))
		}
		done += len(recs)
	}

	var rows, distinct int
	must(db.QueryRow("SELECT COUNT(*), COUNT(DISTINCT event_id) FROM "+table).Scan(&rows, &distinct))
	fmt.Printf("%s：行数 %d，不同 event_id %d，读到消息 %d 条\n", table, rows, distinct, done)
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "ERR:", err)
		os.Exit(1)
	}
}
