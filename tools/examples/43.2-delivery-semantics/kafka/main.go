// 生产版一：Kafka 3.7.0 上的事务、读已提交与 fencing。
//
// 同一条命令的四种模式：
//
//	seed  普通生产者写 n 条（对照组，不开任何事务）
//	txn   事务生产者写 n 条；-end commit|abort|open 决定提交、回滚、挂着不提交
//	read  用指定隔离级别把主题读一遍：-isolation committed|uncommitted
//	fence 两个实例用同一个 transactional.id，看先来的那个怎么被踢掉
//	ctp   消费—处理—生产，位点提交在事务里；-crash 在提交前自杀
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
)

func main() {
	mode := flag.String("mode", "", "seed|txn|read|fence|ctp")
	bs := flag.String("bs", "127.0.0.1:19093", "bootstrap servers")
	topic := flag.String("topic", "", "source topic")
	out := flag.String("out", "", "output topic (ctp)")
	group := flag.String("group", "g-432", "consumer group (ctp)")
	txnID := flag.String("txnid", "tx-432", "transactional.id")
	n := flag.Int("n", 10, "messages")
	end := flag.String("end", "commit", "commit|abort|open")
	iso := flag.String("isolation", "committed", "committed|uncommitted")
	hold := flag.Duration("hold", 12*time.Second, "how long to keep a txn open")
	crash := flag.Bool("crash", false, "exit after producing, before committing")
	naive := flag.Bool("naive", false, "naive ctp: produce then commit offsets, no txn")
	noIdem := flag.Bool("noidem", false, "seed: turn idempotent write off (producerId=-1)")
	flag.Parse()

	ctx := context.Background()
	base := []kgo.Opt{kgo.SeedBrokers(*bs)}

	switch *mode {
	case "seed":
		opts := append(base, kgo.DefaultProduceTopic(*topic))
		if *noIdem {
			opts = append(opts, kgo.DisableIdempotentWrite())
		}
		cl, err := kgo.NewClient(opts...)
		must(err)
		defer cl.Close()
		for i := 0; i < *n; i++ {
			r := &kgo.Record{Topic: *topic, Key: []byte(fmt.Sprintf("evt-%03d", i)),
				Value: []byte(fmt.Sprintf(`{"event":"pay","id":"evt-%03d"}`, i))}
			must(cl.ProduceSync(ctx, r).FirstErr())
		}
		fmt.Printf("普通生产者写入 %d 条到 %s\n", *n, *topic)

	case "txn":
		cl, err := kgo.NewClient(append(base,
			kgo.DefaultProduceTopic(*topic),
			kgo.TransactionalID(*txnID),
			kgo.RequiredAcks(kgo.AllISRAcks()),
		)...)
		must(err)
		defer cl.Close()
		must(cl.BeginTransaction())
		for i := 0; i < *n; i++ {
			r := &kgo.Record{Topic: *topic, Value: []byte(fmt.Sprintf("txn-%s-%03d", *txnID, i))}
			must(cl.ProduceSync(ctx, r).FirstErr())
		}
		fmt.Printf("[%s] 事务已开启，%d 条已写入（还没提交）\n", *txnID, *n)
		switch *end {
		case "commit":
			must(cl.EndTransaction(ctx, kgo.TryCommit))
			fmt.Printf("[%s] 已提交\n", *txnID)
		case "abort":
			must(cl.EndTransaction(ctx, kgo.TryAbort))
			fmt.Printf("[%s] 已回滚\n", *txnID)
		case "open":
			fmt.Printf("[%s] 保持不提交 %s，让另一个进程去读\n", *txnID, *hold)
			time.Sleep(*hold)
			must(cl.EndTransaction(ctx, kgo.TryAbort))
			fmt.Printf("[%s] 挂够时间后回滚\n", *txnID)
		}

	case "read":
		level := kgo.ReadCommitted()
		if *iso == "uncommitted" {
			level = kgo.ReadUncommitted()
		}
		cl, err := kgo.NewClient(append(base,
			kgo.ConsumeTopics(*topic),
			kgo.FetchIsolationLevel(level),
			kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
		)...)
		must(err)
		defer cl.Close()
		// 轮询到"有数据之后再连续空两轮"或超时，避免刚建客户端时抓不到元数据
		var got []*kgo.Record
		empty := 0
		deadline := time.Now().Add(9 * time.Second)
		for time.Now().Before(deadline) {
			cctx, cancel := context.WithTimeout(ctx, 1*time.Second)
			fs := cl.PollFetches(cctx)
			cancel()
			if recs := fs.Records(); len(recs) > 0 {
				got = append(got, recs...)
				empty = 0
			} else if len(got) > 0 {
				if empty++; empty >= 2 {
					break
				}
			}
		}
		fmt.Printf("isolation=%s 读到 %d 条：", *iso, len(got))
		for i, r := range got {
			if i == 5 {
				fmt.Printf(" ...")
				break
			}
			fmt.Printf(" %s@%d", r.Value, r.Offset)
		}
		fmt.Println()

	case "fence":
		a, err := kgo.NewClient(append(base,
			kgo.DefaultProduceTopic(*topic), kgo.TransactionalID(*txnID),
			kgo.RequiredAcks(kgo.AllISRAcks()))...)
		must(err)
		defer a.Close()
		must(a.BeginTransaction())
		must(a.ProduceSync(ctx, &kgo.Record{Topic: *topic, Value: []byte("from-A")}).FirstErr())
		fmt.Printf("实例 A（%s）已开事务并写入一条，故意不提交\n", *txnID)

		b, err := kgo.NewClient(append(base,
			kgo.DefaultProduceTopic(*topic), kgo.TransactionalID(*txnID),
			kgo.RequiredAcks(kgo.AllISRAcks()))...)
		must(err)
		defer b.Close()
		// 同一个 transactional.id 再开事务：broker 要把 epoch 抬高、并先中止 A 那个还在跑的事务，
		// 这中间会返回 CONCURRENT_TRANSACTIONS（可重试），所以这里重试到成功为止。
		var beginErr error
		for i := 0; i < 20; i++ {
			if beginErr = b.BeginTransaction(); beginErr == nil {
				break
			}
			fmt.Printf("  实例 B 第 %d 次 InitProducerId：%v\n", i+1, beginErr)
			time.Sleep(time.Second)
		}
		must(beginErr) // broker 把 epoch 抬高一档，A 从此是僵尸
		fmt.Printf("实例 B（同一个 %s）已开事务：epoch 被抬高\n", *txnID)
		must(b.ProduceSync(ctx, &kgo.Record{Topic: *topic, Value: []byte("from-B")}).FirstErr())
		must(b.EndTransaction(ctx, kgo.TryCommit))
		fmt.Println("实例 B 已提交")

		err = a.ProduceSync(ctx, &kgo.Record{Topic: *topic, Value: []byte("from-A-again")}).FirstErr()
		fmt.Printf("实例 A 再写：err=%v\n", err)
		if err != nil {
			fmt.Printf("  错误类型：%T；是不是 fencing：%v\n", err, isFenced(err))
		}
		_ = a.EndTransaction(ctx, kgo.TryAbort)

	case "ctp":
		opts := append(base,
			kgo.ConsumeTopics(*topic),
			kgo.ConsumerGroup(*group),
			kgo.DisableAutoCommit(),
			kgo.FetchIsolationLevel(kgo.ReadCommitted()),
			kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
			// 进程被 kill -9 时不会发 LeaveGroup，把会话超时调短，重启后不用等 45s
			kgo.SessionTimeout(6*time.Second), kgo.HeartbeatInterval(time.Second),
		)
		if !*naive {
			// 事务版：位点与输出在同一个事务里，要么都生效，要么都不生效
			opts = append(opts, kgo.TransactionalID(*txnID), kgo.RequiredAcks(kgo.AllISRAcks()))
		} else {
			// 朴素版：先写输出，再提交位点，两者不是一个原子动作
			opts = append(opts, kgo.DefaultProduceTopic(*out))
		}
		cl, err := kgo.NewClient(opts...)
		must(err)
		defer cl.Close()

		total := 0
		for total < *n {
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
			if !*naive {
				// 上一个进程被 kill -9 时事务还开着；同一个 transactional.id 再开事务要
				// 先把旧事务中止掉，期间返回 CONCURRENT_TRANSACTIONS（可重试）
				var beginErr error
				for i := 0; i < 20; i++ {
					if beginErr = cl.BeginTransaction(); beginErr == nil {
						break
					}
					time.Sleep(time.Second)
				}
				must(beginErr)
			}
			for _, r := range recs {
				o := &kgo.Record{Topic: *out, Key: r.Key, Value: []byte("out:" + string(r.Value))}
				if err := cl.ProduceSync(ctx, o).FirstErr(); err != nil {
					if !*naive {
						_ = cl.EndTransaction(ctx, kgo.TryAbort)
					}
					must(err)
				}
			}
			if *crash {
				fmt.Printf("读完 %d 条、输出写完，位点还没提交就 exit 137（模拟 kill -9）\n", len(recs))
				os.Exit(137)
			}
			if !*naive {
				cl.MarkCommitRecords(recs...)
				must(cl.CommitUncommittedOffsets(ctx)) // SendOffsetsToTransaction：位点进事务
				must(cl.EndTransaction(ctx, kgo.TryCommit))
			} else {
				must(cl.CommitRecords(ctx, recs...))
			}
			total += len(recs)
		}
		fmt.Printf("读到 %d 条，输出与位点都已提交\n", total)

	default:
		fmt.Fprintln(os.Stderr, "need -mode")
		os.Exit(2)
	}
}

func isFenced(err error) bool {
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "fenc") || strings.Contains(s, "epoch") || strings.Contains(s, "producer")
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "ERR:", err)
		os.Exit(1)
	}
}
