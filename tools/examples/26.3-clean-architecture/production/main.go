// ④ 最外圈：组装点。整个程序只有这里 import gorm / 知道网关地址。
// 业务层（entity + usecase）与原理版逐字相同，换的是仓库和通知两个适配器。
package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"

	"clean263/production/adapter"
	"clean263/production/entity"
	"clean263/production/usecase"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func main() {
	dsn := flag.String("dsn", "root:example@tcp(127.0.0.1:56398)/clean263?charset=utf8mb4&parseTime=True&loc=Local", "MySQL DSN")
	gateway := flag.String("gateway", "http://127.0.0.1:28081", "通知网关地址")
	fixed := flag.String("fixed-time", "2026-10-24T15:00:00Z", "固定业务时间，便于复跑")
	reset := flag.Bool("reset", false, "可退：只删本演示写入的订单，不动表结构")
	dryRun := flag.Bool("dry-run", false, "只连库校验配置，不写数据")
	flag.Parse()

	db, err := gorm.Open(mysql.Open(*dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		fmt.Fprintf(os.Stderr, "FATAL 连接数据库失败: %v\n", err)
		os.Exit(2)
	}
	sqlDB, err := db.DB()
	if err != nil {
		fmt.Fprintf(os.Stderr, "FATAL 取连接池失败: %v\n", err)
		os.Exit(2)
	}
	if err := sqlDB.Ping(); err != nil {
		fmt.Fprintf(os.Stderr, "FATAL Ping 失败: %v\n", err)
		os.Exit(2)
	}
	defer sqlDB.Close()

	if *reset {
		res := db.Exec("DELETE FROM orders_263 WHERE id LIKE ?", "A%")
		fmt.Printf("可退：删除 %d 行（表结构未动）\n", res.RowsAffected)
		return
	}
	if err := adapter.Migrate(db); err != nil {
		fmt.Fprintf(os.Stderr, "FATAL 建表失败: %v\n", err)
		os.Exit(2)
	}
	if *dryRun {
		var n int64
		db.Table("orders_263").Count(&n)
		fmt.Printf("dry-run：连库成功，orders_263 共 %d 行，本次写入 0 行\n", n)
		return
	}

	// 先清掉本演示的旧数据，保证每次跑都是干净起点（只删 A% 订单）。
	db.Exec("DELETE FROM orders_263 WHERE id LIKE ?", "A%")

	repo := &adapter.GormOrderRepo{DB: db}
	// 造三条 CREATED 种子：A1001 正常、A1009 触发网关 500、A1002 触发网关不可达。
	for _, id := range []string{"A1001", "A1009", "A1002"} {
		if err := repo.Save(context.Background(),
			&entity.Order{ID: id, Amount: 9900, Status: "CREATED"}); err != nil {
			fmt.Fprintf(os.Stderr, "FATAL 造种子失败: %v\n", err)
			os.Exit(2)
		}
	}

	t, err := time.Parse(time.RFC3339, *fixed)
	if err != nil {
		fmt.Fprintf(os.Stderr, "FATAL 固定时间格式错: %v\n", err)
		os.Exit(3)
	}
	clock := adapter.FixedClock{T: t}
	client := &http.Client{Timeout: 1 * time.Second}

	// 组装点：唯一知道「用 gorm 仓库 + HTTP 网关 + 固定时钟」的地方。
	uc := usecase.NewPayOrder(repo,
		&adapter.HttpNotifier{Endpoint: *gateway, Client: client}, clock)

	got, err := uc.Handle(context.Background(), usecase.PayCommand{OrderID: "A1001"})
	fmt.Printf("① 正常支付：%+v err=%v\n", got, err)
	_, err = uc.Handle(context.Background(), usecase.PayCommand{OrderID: "A1001"})
	fmt.Printf("② 重复支付：err=%v\n", err)
	_, err = uc.Handle(context.Background(), usecase.PayCommand{OrderID: "Z404"})
	fmt.Printf("③ 订单不存在：err=%v\n", err)
	_, err = uc.Handle(context.Background(), usecase.PayCommand{OrderID: "A1009"})
	fmt.Printf("④ 网关 500：err=%v\n", err)

	// 换一个坏网关地址，验证「换依赖只改组装点，不改业务代码」。
	ucBad := usecase.NewPayOrder(repo,
		&adapter.HttpNotifier{Endpoint: "http://127.0.0.1:28099", Client: client}, clock)
	_, err = ucBad.Handle(context.Background(), usecase.PayCommand{OrderID: "A1002"})
	fmt.Printf("⑤ 网关不可达：err=%v\n", err)
}
