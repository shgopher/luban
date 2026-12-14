// 生产版：真实 MySQL 8.0.46 + GORM v1.31.2 出口 + 真 HTTP 服务/CLI 两个入口。
// 导入路径只有 gorm / mysql 驱动出现在出口适配器里；core 包与原理版逐字相同。
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"hex265/core"
)

// ---- 出口适配器：GORM 实现 OrderRepo，唯一认识 *gorm.DB 的地方 ----
type gormOrderRepo struct{ db *gorm.DB }

// 这就是读者熟悉的 db.Where(...).Find(...) 的按主键版本。
func (r *gormOrderRepo) Find(ctx context.Context, id string) (*core.Order, error) {
	var row orderRow
	res := r.db.WithContext(ctx).Where("id = ?", id).First(&row)
	if errors.Is(res.Error, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("%w: %s", core.ErrNotFound, id)
	}
	if res.Error != nil {
		return nil, res.Error
	}
	return &core.Order{ID: row.ID, Status: row.Status, Version: row.Version}, nil
}

func (r *gormOrderRepo) Save(ctx context.Context, o *core.Order) error {
	return r.db.WithContext(ctx).Model(&orderRow{}).Where("id = ?", o.ID).
		Updates(map[string]any{"status": o.Status, "version": o.Version}).Error
}

// outboxBus 把事件写进同一张表，是"事件发布失败不丢业务"的生产做法。
type outboxBus struct{ db *gorm.DB }

func (b *outboxBus) Publish(ctx context.Context, topic string, payload map[string]any) error {
	raw, _ := json.Marshal(payload)
	return b.db.WithContext(ctx).Exec(
		"INSERT INTO outbox(topic, payload) VALUES (?, ?)", topic, string(raw),
	).Error
}

type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now() }

type orderRow struct {
	ID      string `gorm:"primaryKey;size:32"`
	Status  string `gorm:"size:16"`
	Version int
}

// 显式钉死表名，避免 GORM 把 orderRow 复数化成 order_rows。
func (orderRow) TableName() string { return "orders" }

// ---- 左侧入口一：HTTP 适配器，只翻译协议 ----
type httpAdapter struct{ uc *core.CancelOrder }

func (a *httpAdapter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "只支持 POST"})
		return
	}
	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/orders/"), "/cancel")
	var body struct {
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求体不是合法 JSON"})
		return
	}
	o, err := a.uc.Handle(r.Context(), id, body.Reason)
	if err != nil {
		code := http.StatusInternalServerError
		switch {
		case errors.Is(err, core.ErrNotFound):
			code = http.StatusNotFound
		case errors.Is(err, core.ErrShipped):
			code = http.StatusConflict
		case errors.Is(err, core.ErrEmptyReason):
			code = http.StatusBadRequest
		}
		writeJSON(w, code, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"order_id": o.ID, "status": o.Status})
}

func writeJSON(w http.ResponseWriter, code int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(body)
}

// ---- 左侧入口二：CLI 适配器，同一核心，零改动 ----
type cliAdapter struct{ uc *core.CancelOrder }

func (c *cliAdapter) Run(ctx context.Context, args []string) {
	if len(args) < 2 {
		fmt.Println("CLI -> err=用法: cancel <order_id> <reason>")
		return
	}
	o, err := c.uc.Handle(ctx, args[0], strings.Join(args[1:], " "))
	if err != nil {
		fmt.Printf("CLI %s -> err=%v\n", args[0], err)
		return
	}
	fmt.Printf("CLI %s -> %s version=%d\n", o.ID, o.Status, o.Version)
}

func main() {
	dsn := flag.String("dsn", "", "MySQL DSN；为空表示故意连错，用来演示失败路径")
	addr := flag.String("addr", ":18065", "HTTP 监听地址")
	mode := flag.String("mode", "cli", "cli 或 serve")
	cliArgs := flag.String("args", "", "CLI 参数：订单号 + 原因")
	flag.Parse()

	if *dsn == "" {
		fmt.Fprintln(os.Stderr, "DSN_EMPTY：无法连接数据库（这是故意的失败路径）")
		os.Exit(2)
	}
	db, err := gorm.Open(mysql.Open(*dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		fmt.Fprintf(os.Stderr, "OPEN_FAIL: %v\n", err)
		os.Exit(2)
	}

	// 组装点：唯一决定"接哪个端口实现"的地方。换出口只改这里。
	uc := core.NewCancelOrder(&gormOrderRepo{db: db}, &outboxBus{db: db}, systemClock{})

	switch *mode {
	case "serve":
		fmt.Printf("SERVING %s\n", *addr)
		_ = http.ListenAndServe(*addr, &httpAdapter{uc: uc})
	case "cli":
		parts := strings.Fields(*cliArgs)
		(&cliAdapter{uc: uc}).Run(context.Background(), parts)
	}
}
