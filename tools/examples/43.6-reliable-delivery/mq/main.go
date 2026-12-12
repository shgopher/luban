package main

// 43.6 生产版：Kafka 3.7.0 + Redis 7 + MySQL 8.0 上的"可靠投递 + 幂等消费"闭环。
//
// 四个开关，对应正文里的四件事：
//   -dedup   none / redis / check-set / mysql   → 去重表放在哪、"检查+写入"是否原子
//   -keygen  producer / consumer               → 去重键由谁生成（生成错了去重永远不命中）
//   -max-retry / -timeout                       → 一条消息试几次、每次最多等多久
//   -crash-at / -commit-every                   → 位点什么时候提交、崩溃时丢多少重多少
//
// 用法（详细跑法见同目录 run-prod.sh 与 README.md）：
//   go run ./mq -mode produce -topic t1 -n 20 -bad-at 7 -hang-at 13
//   go run ./mq -mode consume -topic t1 -group g1 -dedup redis -commit-every 5 -crash-at 12

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"sync"
	"syscall"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/redis/go-redis/v9"
	"github.com/twmb/franz-go/pkg/kgo"
)

// Payload 是一条业务消息。event_id 由生产者生成，是幂等的锚点：
// 同一次业务操作无论重投多少次，event_id 都不变。
type Payload struct {
	EventID string `json:"event_id"`
	Amount   int    `json:"amount"`
	HangMs   int    `json:"hang_ms,omitempty"` // >0 表示这条消息"处理很慢"，用来演示超时
}

var (
	mode     = flag.String("mode", "consume", "produce / consume / race")
	topic    = flag.String("topic", "", "主题")
	group    = flag.String("group", "", "消费组")
	dlqTopic = flag.String("dlq", "", "死信主题（默认 <topic>-dlq）")
	bs       = flag.String("bs", "127.0.0.1:19096", "Kafka 地址")
	redisAdr = flag.String("redis", "127.0.0.1:16379", "Redis 地址")
	dsn      = flag.String("dsn", "root:luban432@tcp(127.0.0.1:13317)/luban432?parseTime=true", "MySQL DSN")
	n        = flag.Int("n", 20, "生产条数")
	badAt    = flag.Int("bad-at", 0, "把第几条写成非法 JSON（从 1 开始，0=不写）")
	hangAt   = flag.Int("hang-at", 0, "第几条模拟处理很慢（毫秒见 -hang-ms）")
	hangMs   = flag.Int("hang-ms", 30000, "慢消息要处理多久")

	dedup      = flag.String("dedup", "none", "none / redis / check-set / mysql")
	keygen     = flag.String("keygen", "producer", "producer / consumer")
	commitEach = flag.Int("commit-every", 5, "每处理几条提交一次位点")
	crashAt    = flag.Int("crash-at", 0, "处理到第几条时 kill -9（0=不崩）")
	maxRetry   = flag.Int("max-retry", 3, "单条消息最多试几次（0=无限重试）")
	timeout    = flag.Duration("timeout", 2*time.Second, "单次处理超时")
	limit      = flag.Int("limit", 0, "最多消费几条后退出（0=不设限）")
	idle       = flag.Duration("idle", 0, "多久没收到新消息就退出（0=不设限），重放时用")
	rounds     = flag.Int("rounds", 20, "race 模式的轮数")
	backend    = flag.String("backend", "redis", "race 模式的后端：redis / mysql")
	verbose    = flag.Bool("v", true, "打印每条消息的处理结果")
)

func main() {
	flag.Parse()
	switch *mode {
	case "produce":
		must(produce())
	case "consume":
		must(consume())
	case "race":
		must(race())
	default:
		must(fmt.Errorf("未知 mode: %s", *mode))
	}
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
}

// ---------- 生产 ----------

func produce() error {
	if *badAt > *n {
		return fmt.Errorf("-bad-at %d 超过 -n %d", *badAt, *n)
	}
	cl, err := kgo.NewClient(kgo.SeedBrokers(*bs), kgo.DefaultProduceTopic(*topic))
	if err != nil {
		return err
	}
	defer cl.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	for i := 1; i <= *n; i++ {
		p := Payload{EventID: fmt.Sprintf("evt-%04d", i), Amount: 100 + i}
		if i == *hangAt {
			p.HangMs = *hangMs
		}
		var body []byte
		if i == *badAt {
			body = []byte(`{"event_id": ` + fmt.Sprintf("%q", p.EventID) + `, "amount": `) // 缺右括号，解析必失败
		} else {
			body, err = json.Marshal(p)
			if err != nil {
				return err
			}
		}
		if err := cl.ProduceSync(ctx, &kgo.Record{Value: body}).FirstErr(); err != nil {
			return err
		}
	}
	fmt.Printf("已生产 %d 条到 %s（非法 JSON: %d，慢消息: %d）\n", *n, *topic, *badAt, *hangAt)
	return nil
}

// ---------- 消费 ----------

type consumer struct {
	db       *sql.DB
	rdb      *redis.Client
	dlq      *kgo.Client
	dlqTopic string

	applied, skipped, dlqed, failed int
}

func consume() error {
	c := &consumer{}
	var err error
	if *dedup == "redis" || *dedup == "check-set" || *mode == "race" {
		c.rdb = redis.NewClient(&redis.Options{Addr: *redisAdr})
		defer c.rdb.Close()
	}
	// 业务表一律要写：dedup=none/redis/check-set 写的是没有唯一键的对照表，
	// dedup=mysql 写的是带唯一键的那张——两者行数一比，才知道去重有没有生效。
	c.db, err = sql.Open("mysql", *dsn)
	if err != nil {
		return err
	}
	defer c.db.Close()
	if *dlqTopic == "" {
		*dlqTopic = *topic + "-dlq"
	}
	c.dlqTopic = *dlqTopic
	c.dlq, err = kgo.NewClient(kgo.SeedBrokers(*bs), kgo.DefaultProduceTopic(*dlqTopic))
	if err != nil {
		return err
	}
	defer c.dlq.Close()

	cl, err := kgo.NewClient(
		kgo.SeedBrokers(*bs),
		kgo.ConsumerGroup(*group),
		kgo.ConsumeTopics(*topic),
		kgo.DisableAutoCommit(),                          // 位点什么时候提交，必须由我们决定
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()), // 新组从最早开始，方便复跑
		kgo.FetchMaxWait(200*time.Millisecond),            // broker 端一次长轮询最多等 200ms；默认 5s
	)
	if err != nil {
		return err
	}
	defer cl.Close()

	ctx := context.Background()
	var pending []*kgo.Record // 已处理、还没提交位点的记录
	handled := 0

	for *limit == 0 || handled < *limit {
		// franz-go 的 PollFetches 只在有数据或错误时返回，空轮询永远不醒。
		// 所以「多久没新消息就退出」要靠给每次 poll 设超时来实现：超时返回空，
		// 就说明 broker 上已经没有待投递的消息了。
		pollCtx := ctx
		cancel := context.CancelFunc(func() {})
		if *idle > 0 && handled > 0 {
			pollCtx, cancel = context.WithTimeout(ctx, *idle)
		}
		fetches := cl.PollFetches(pollCtx)
		cancel()
		// poll 超时是预期的空闲信号；其他错误才是真错误。
		if err := fetches.Err(); err != nil &&
			!errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, context.Canceled) {
			return err
		}
		if *idle > 0 && handled > 0 && fetches.NumRecords() == 0 {
			break // 一个空批 + 达到空闲时限：broker 上没有更多消息了，收工
		}
		iter := fetches.RecordIter()
		for !iter.Done() {
			rec := iter.Next()
			c.handle(ctx, rec)
			handled++
			pending = append(pending, rec)

			if *crashAt > 0 && handled == *crashAt {
				fmt.Printf("  !! 处理到第 %d 条，位点还停在上一批提交处，进程被 SIGKILL\n", handled)
				_ = syscall.Kill(os.Getpid(), syscall.SIGKILL) // 不给收尾机会，模拟 OOM / 机房掉电
				select {}                                       // 等信号生效
			}
			if len(pending) >= *commitEach {
				if err := cl.CommitRecords(ctx, pending...); err != nil {
					return err
				}
				pending = nil
				if *verbose {
					fmt.Printf("     -- 提交位点（已处理 %d 条）\n", handled)
				}
			}
			if *limit > 0 && handled >= *limit {
				break
			}
		}
	}
	if len(pending) > 0 {
		if err := cl.CommitRecords(ctx, pending...); err != nil {
			return err
		}
	}
	fmt.Printf("本次共处理 %d 条：写业务 %d 次、去重跳过 %d 次、转死信 %d 条、失败 %d 次\n",
		handled, c.applied, c.skipped, c.dlqed, c.failed)
	return nil
}

// handle 是一条消息的完整失败策略：有限重试 → 超时 → 死信，任何一步都不许无限等。
func (c *consumer) handle(ctx context.Context, rec *kgo.Record) {
	for attempt := 1; ; attempt++ {
		err := c.attempt(ctx, rec, attempt)
		if err == nil {
			return
		}
		c.failed++
		fmt.Printf("  evt=%s 第 %d 次尝试失败: %v\n", recKey(rec), attempt, err)
		if *maxRetry > 0 && attempt >= *maxRetry {
			c.toDLQ(ctx, rec, attempt, err) // 试满了：转死信，位点继续前进
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// attempt 做三件事：拿幂等键 → 占去重位 → 写业务。任何一步失败，都要把去重位放回去。
func (c *consumer) attempt(ctx context.Context, rec *kgo.Record, attempt int) error {
	var p Payload
	if err := json.Unmarshal(rec.Value, &p); err != nil {
		return fmt.Errorf("反序列化失败: %w", err) // 毒消息：重试多少次都不会成功
	}
	key := c.keyOf(rec, &p, attempt)

	if claimed, err := c.claim(ctx, key); err != nil {
		return err
	} else if !claimed {
		c.skipped++
		if *verbose {
			fmt.Printf("  evt=%s 去重键已存在，跳过（第 %d 次投递）\n", p.EventID, attempt)
		}
		return nil
	}

	// 单次处理限时：慢依赖不能把整个 poll 拖死
	tctx, cancel := context.WithTimeout(ctx, *timeout)
	defer cancel()

	if p.HangMs > 0 {
		select {
		case <-time.After(time.Duration(p.HangMs) * time.Millisecond):
			// 慢但成功
		case <-tctx.Done():
			c.release(ctx, key) // 没写成，去重位必须放回去
			return fmt.Errorf("处理超时（%s）", *timeout)
		}
	}

	if err := c.applyEffect(tctx, p); err != nil {
		if errors.Is(err, errAlreadyApplied) {
			c.skipped++ // 唯一键挡下了重复写，等同于去重命中
			return nil
		}
		c.release(ctx, key)
		return err
	}
	c.applied++
	if *verbose {
		fmt.Printf("  evt=%s 写入业务表（第 %d 次投递）\n", p.EventID, attempt)
	}
	return nil
}

var errAlreadyApplied = errors.New("已经应用过")

// keyOf 生成去重键。keygen=producer 时用生产者给的 event_id；
// keygen=consumer 时每次重投都生成新键——这正是"去重永远不命中"的经典事故写法。
func (c *consumer) keyOf(rec *kgo.Record, p *Payload, attempt int) string {
	if *keygen == "consumer" {
		return fmt.Sprintf("dedupe:%s-%d", rec.Topic, time.Now().UnixNano())
	}
	return "dedupe:" + p.EventID
}

// claim 占住去重位。四种写法决定"并发时会不会放两个消费者进去"。
func (c *consumer) claim(ctx context.Context, key string) (bool, error) {
	switch *dedup {
	case "none":
		return true, nil

	case "redis": // SET NX EX：检查与写入是一个原子命令
		return c.rdb.SetNX(ctx, key, "1", 24*time.Hour).Result()

	case "check-set": // 先 GET 再 SET：两条命令之间有缝
		got, err := c.rdb.Get(ctx, key).Result()
		if err == nil && got != "" {
			return false, nil
		}
		if err != nil && !errors.Is(err, redis.Nil) {
			return false, err
		}
		time.Sleep(2 * time.Millisecond) // 把"检查"和"写入"之间的窗口放大到看得见
		return c.rdb.SetNX(ctx, key, "1", 24*time.Hour).Result()

	case "mysql": // 不用单独的键表：业务表的唯一键本身就是去重位（见 applyEffect）
		return true, nil

	default:
		return false, fmt.Errorf("未知 -dedup: %s", *dedup)
	}
}

func (c *consumer) release(ctx context.Context, key string) {
	if c.rdb != nil {
		if err := c.rdb.Del(ctx, key).Err(); err != nil {
			fmt.Fprintf(os.Stderr, "  放回去重位失败: %v\n", err)
		}
	}
}

// applyEffect 是真正的业务写入。dedup=mysql 时这里靠唯一键兜底：
// 第二次 INSERT 会撞 1062，把它当"已经应用过"处理，而不是当失败。
func (c *consumer) applyEffect(ctx context.Context, p Payload) error {
	if *dedup == "mysql" {
		_, err := c.db.ExecContext(ctx,
			`INSERT INTO payment_effect(event_id, amount) VALUES (?, ?)`, p.EventID, p.Amount)
		var me *mysql.MySQLError
		if errors.As(err, &me) && me.Number == 1062 {
			return errAlreadyApplied
		}
		return err
	}
	_, err := c.db.ExecContext(ctx,
		`INSERT INTO payment_effect_naive(event_id, amount) VALUES (?, ?)`, p.EventID, p.Amount)
	return err
}

func (c *consumer) toDLQ(ctx context.Context, rec *kgo.Record, attempt int, cause error) {
	if err := c.dlq.ProduceSync(ctx, &kgo.Record{
		Key:   rec.Key,
		Value: rec.Value,
		Headers: []kgo.RecordHeader{
			{Key: "attempts", Value: []byte(fmt.Sprint(attempt))},
			{Key: "last_error", Value: []byte(cause.Error())},
			{Key: "from", Value: []byte(rec.Topic)},
		},
	}).FirstErr(); err != nil {
		fmt.Fprintf(os.Stderr, "  写死信失败（这条会随位点提交而丢失）: %v\n", err)
		return
	}
	c.dlqed++
	fmt.Printf("  evt=%s 试满 %d 次，转入死信 %s\n", recKey(rec), attempt, c.dlqTopic)
}

// recKey 只用于日志：能从 JSON 里取 event_id 就取，取不到就退化成原始字节。
func recKey(rec *kgo.Record) string {
	var p Payload
	if json.Unmarshal(rec.Value, &p) == nil && p.EventID != "" {
		return p.EventID
	}
	return string(rec.Value)
}

// ---------- race：并发下的原子性 ----------

// race 让两个消费者同时抢同一个去重位，统计"两个都放行"的比例。
// 这是原理版第 3 节的真实版：同样的模型，换成真的 Redis / MySQL。
func race() error {
	switch *backend {
	case "redis":
		rdb := redis.NewClient(&redis.Options{Addr: *redisAdr})
		defer rdb.Close()
		ctx := context.Background()

		var bothCheckSet, bothSetNX int
		for i := 0; i < *rounds; i++ {
			key := fmt.Sprintf("race:%s:%d", *topic, i)
			rdb.Del(ctx, key)

			// 先查再插：两个消费者都查完，再各自写。
			// 事故写法的要点：写入用普通 SET，不做原子检查——
			// 检查时都没有键，写入时两条都成功。
			var wg sync.WaitGroup
			gate := make(chan struct{})
			passed := make([]bool, 2)
			for k := 0; k < 2; k++ {
				wg.Add(1)
				go func(k int) {
					defer wg.Done()
					got, _ := rdb.Get(ctx, key).Result()
					<-gate // 两个都查完了，才允许写
					err := rdb.Set(ctx, key, "1", time.Minute).Err()
					passed[k] = got == "" && err == nil
				}(k)
			}
			close(gate)
			wg.Wait()
			if passed[0] && passed[1] {
				bothCheckSet++
			}

			// SETNX：只有一条命令，天然只有一个成功
			rdb.Del(ctx, key)
			var wg2 sync.WaitGroup
			res := make([]bool, 2)
			for k := 0; k < 2; k++ {
				wg2.Add(1)
				go func(k int) {
					defer wg2.Done()
					ok, _ := rdb.SetNX(ctx, key, "1", time.Minute).Result()
					res[k] = ok
				}(k)
			}
			wg2.Wait()
			if res[0] && res[1] {
				bothSetNX++
			}
		}
		fmt.Printf("Redis 7，%d 轮，每轮两个消费者抢同一个键\n", *rounds)
		fmt.Printf("  先查再插：两个都放行 %d 轮\n", bothCheckSet)
		fmt.Printf("  SETNX   ：两个都放行 %d 轮\n", bothSetNX)
		return nil

	case "mysql":
		db, err := sql.Open("mysql", *dsn)
		if err != nil {
			return err
		}
		defer db.Close()
		fmt.Printf("MySQL 8.0，%d 轮，每轮两个并发 INSERT 同一个 event_id\n", *rounds)
		for _, tbl := range []string{"payment_effect_naive", "payment_effect"} {
			if _, err := db.Exec("TRUNCATE " + tbl); err != nil {
				return err
			}
			for i := 0; i < *rounds; i++ {
				var wg sync.WaitGroup
				for k := 0; k < 2; k++ {
					wg.Add(1)
					go func() {
						defer wg.Done()
						// 唯一键表会返回 1062，没有唯一键的表两条都进
						_, _ = db.Exec("INSERT INTO "+tbl+"(event_id, amount) VALUES (?, ?)", "evt-race", 1)
					}()
				}
				wg.Wait()
			}
			var rows int
			if err := db.QueryRow("SELECT COUNT(*) FROM " + tbl).Scan(&rows); err != nil {
				return err
			}
			fmt.Printf("  %-22s 写入 %d 行（正确值 %d）\n", tbl, rows, *rounds)
		}
		return nil
	}
	return fmt.Errorf("未知 -backend: %s", *backend)
}
