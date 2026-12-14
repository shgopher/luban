// 生产版：真 RocketMQ 5.3.0 事务消息 + 真 MySQL 8.0.46 本地事务表。
// 覆盖四条路径：正常 COMMIT、确认丢失靠回查转正、本地回滚回查丢弃、UNKNOWN 超限丢弃。
package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/apache/rocketmq-client-go/v2"
	"github.com/apache/rocketmq-client-go/v2/primitive"
	"github.com/apache/rocketmq-client-go/v2/producer"
	_ "github.com/go-sql-driver/mysql"
)

const (
	topic = "T247_OrderTx"
	group = "G247_OrderTxProducer"
)

var (
	scenario = flag.String("scenario", "commit", "commit / lost-ack / rollback / unknown")
	dryRun   = flag.Bool("dry-run", false, "只打印将执行什么，不连 MQ / MySQL")
	dsn      = flag.String("dsn", "root:saga245root@tcp(127.0.0.1:13345)/lab247?parseTime=true", "MySQL DSN")
	ns       = flag.String("ns", "127.0.0.1:19876", "RocketMQ NameServer 地址")
)

// listener 持有本地事务表。真实部署里 db 指向业务库，回查跨实例也要查这张表。
type listener struct {
	mu        sync.Mutex
	db        *sql.DB
	scenario  string
	checkCnt  int
	orderID   string
}

// initDB 只建自己的库表和行，不 DROP、不删任何已有对象。
func initDB(dsn string) (*sql.DB, error) {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		return nil, err
	}
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS tx_log247 (
		order_id VARCHAR(64) PRIMARY KEY,
		state    VARCHAR(16) NOT NULL,
		updated_at DATETIME NOT NULL DEFAULT NOW()
	) ENGINE=InnoDB`)
	return db, err
}

// ExecuteLocalTransaction：本地事务写状态表，返回什么状态由场景决定。
func (l *listener) ExecuteLocalTransaction(msg *primitive.Message) primitive.LocalTransactionState {
	l.orderID = string(msg.Body)
	l.mu.Lock()
	state := "COMMITTED"
	if l.scenario == "rollback" {
		state = "ROLLED_BACK"
	}
	if l.db != nil {
		_, err := l.db.Exec(`INSERT INTO tx_log247(order_id, state) VALUES(?, ?)
			ON DUPLICATE KEY UPDATE state=VALUES(state), updated_at=NOW()`, l.orderID, state)
		if err != nil {
			fmt.Printf("  本地事务写库失败：%v → ROLLBACK\n", err)
			l.mu.Unlock()
			return primitive.RollbackMessageState
		}
	}
	l.mu.Unlock()
	fmt.Printf("  本地事务：%s → %s\n", l.orderID, state)

	switch l.scenario {
	case "commit":
		return primitive.CommitMessageState // 正常两段：自己回 COMMIT
	case "rollback":
		return primitive.RollbackMessageState // 本地已回滚，明确丢弃
	default:
		// lost-ack / unknown：故意回 UNKNOWN，让 Broker 走回查。
		// 真实场景对应「确认包在网络里丢了」或「提交结果未知」。
		return primitive.UnknowState
	}
}

// CheckLocalTransaction：只读本地事务表，绝不重复执行业务。
func (l *listener) CheckLocalTransaction(msg *primitive.MessageExt) primitive.LocalTransactionState {
	l.mu.Lock()
	l.checkCnt++
	n := l.checkCnt
	l.mu.Unlock()
	id := string(msg.Body)

	if l.scenario == "unknown" {
		fmt.Printf("  ↻ 第%d次回查 %s：查表无结论 → UNKNOWN\n", n, id)
		return primitive.UnknowState
	}

	var state string
	if l.db == nil {
		state = "COMMITTED"
	} else if err := l.db.QueryRow("SELECT state FROM tx_log247 WHERE order_id=?", id).Scan(&state); err != nil {
		fmt.Printf("  ↻ 第%d次回查 %s：查不到 → UNKNOWN\n", n, id)
		return primitive.UnknowState
	}
	fmt.Printf("  ↻ 第%d次回查 %s：本地事务表 state=%s\n", n, id, state)
	if state == "COMMITTED" {
		return primitive.CommitMessageState
	}
	return primitive.RollbackMessageState
}

func main() {
	flag.Parse()
	if *dryRun {
		fmt.Printf("[dry-run] 将发送事务消息 topic=%s group=%s scenario=%s ns=%s\n", topic, group, *scenario, *ns)
		fmt.Println("[dry-run] 不连 MQ / MySQL，不写任何行；这是可退开关。")
		return
	}

	db, err := initDB(*dsn)
	if err != nil {
		fmt.Printf("MySQL 连接失败：%v\n", err)
		os.Exit(2)
	}
	defer db.Close()

	l := &listener{db: db, scenario: *scenario}
	p, err := rocketmq.NewTransactionProducer(
		l,
		producer.WithNameServer([]string{*ns}),
		producer.WithGroupName(group),
		producer.WithRetry(1),
	)
	if err != nil {
		fmt.Printf("创建生产者失败：%v\n", err)
		os.Exit(3)
	}
	if err := p.Start(); err != nil {
		fmt.Printf("启动生产者失败：%v\n", err)
		os.Exit(4)
	}
	defer p.Shutdown()

	orderID := "order-247-" + *scenario + "-" + strconv.FormatInt(time.Now().UnixMilli(), 10)
	msg := primitive.NewMessage(topic, []byte(orderID))
	fmt.Printf("发事务消息：topic=%s orderID=%s\n", topic, orderID)
	res, err := p.SendMessageInTransaction(context.Background(), msg)
	if err != nil {
		fmt.Printf("发送失败：%v\n", err)
		os.Exit(5)
	}
	fmt.Printf("  发送返回：%s\n", res.String())

	// 回查是异步的：留时间给 Broker 定时回查（本环境 transactionCheckInterval=3s）。
	if *scenario == "lost-ack" || *scenario == "unknown" {
		wait := 12 * time.Second
		if *scenario == "unknown" {
			wait = 55 * time.Second // 15 次 × 3s，看到超限丢弃
		}
		fmt.Printf("  等待 Broker 回查 %v …\n", wait)
		time.Sleep(wait)
	}
	fmt.Println("完成。")
}
