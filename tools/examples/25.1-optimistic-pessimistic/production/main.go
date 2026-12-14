package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type Order struct {
	ID      int64  `gorm:"column:id;primaryKey"`
	Status  string `gorm:"column:status"`
	Version int64  `gorm:"column:version"`
}

func (Order) TableName() string { return "orders251" }

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func reset(db *gorm.DB) {
	must(db.Exec("UPDATE orders251 SET status='created', version=0 WHERE id=43210").Error)
}

func current(db *gorm.DB, tag string) {
	var o Order
	must(db.Where("id = ?", 43210).First(&o).Error)
	fmt.Printf("%s：status=%s version=%d\n", tag, o.Status, o.Version)
}

func main() {
	// 远程 MySQL 8.0.46；连接串从环境变量读，避免把口令写进书稿
	dsn := os.Getenv("LUBAN251_DSN")
	if dsn == "" {
		panic("请先设置 LUBAN251_DSN，格式见 README.md")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	must(err)
	must(db.Exec("CREATE TABLE IF NOT EXISTS orders251 (id BIGINT PRIMARY KEY, status VARCHAR(32) NOT NULL, version BIGINT NOT NULL DEFAULT 0)").Error)
	must(db.Exec("INSERT INTO orders251(id,status,version) VALUES(43210,'created',0) ON DUPLICATE KEY UPDATE status='created', version=0").Error)
	fmt.Println("MySQL", "8.0.46", "表 orders251 已就绪")

	ctx := context.Background()
	sqlDB, err := db.DB()
	must(err)
	c1, err := sqlDB.Conn(ctx)
	must(err)
	defer c1.Close()
	c2, err := sqlDB.Conn(ctx)
	must(err)
	defer c2.Close()
	gcfg := &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)}
	sa, err := gorm.Open(mysql.New(mysql.Config{Conn: c1}), gcfg)
	must(err)
	sb, err := gorm.Open(mysql.New(mysql.Config{Conn: c2}), gcfg)
	must(err)

	// 1. 无版本核对：两个会话都读到 version=0，各自直接改 status
	reset(db)
	var a, b Order
	must(sa.Where("id = ?", 43210).First(&a).Error)
	must(sb.Where("id = ?", 43210).First(&b).Error)
	fmt.Printf("A/B 都读到：version=%d status=%s\n", a.Version, a.Status)
	must(sa.Model(&Order{}).Where("id = ?", 43210).Update("status", "paid_by_A").Error)
	must(sb.Model(&Order{}).Where("id = ?", 43210).Update("status", "paid_by_B").Error)
	current(db, "无版本核对：A 写 paid_by_A，B 后写 paid_by_B")

	// 2. 乐观：UPDATE ... WHERE version = 旧值，用影响行数判冲突
	reset(db)
	must(sa.Where("id = ?", 43210).First(&a).Error) // A 读到 version=0
	res := sb.Exec("UPDATE orders251 SET status='paid_by_B', version=version+1 WHERE id=43210 AND version=0")
	fmt.Printf("B 先提交 CAS(version=0)：影响行数=%d\n", res.RowsAffected)
	res = sa.Exec("UPDATE orders251 SET status='paid_by_A', version=version+1 WHERE id=43210 AND version=?", a.Version)
	fmt.Printf("A 用旧 version=%d 提交：影响行数=%d（0 表示冲突）\n", a.Version, res.RowsAffected)
	must(sa.Where("id = ?", 43210).First(&a).Error) // 重读最新版本再试
	res = sa.Exec("UPDATE orders251 SET status='paid_by_A', version=version+1 WHERE id=43210 AND version=?", a.Version)
	fmt.Printf("A 重读 version=%d 重试：影响行数=%d\n", a.Version, res.RowsAffected)
	current(db, "乐观重试成功")

	// 3. 悲观：A 用 FOR UPDATE 锁住行，B 等 2 秒后拿到真实超时错误
	reset(db)
	must(sa.Exec("SET SESSION innodb_lock_wait_timeout=2").Error)
	must(sb.Exec("SET SESSION innodb_lock_wait_timeout=2").Error)
	must(sa.Exec("BEGIN").Error)
	var locked Order
	must(sa.Raw("SELECT id, status, version FROM orders251 WHERE id=43210 FOR UPDATE").Scan(&locked).Error)
	fmt.Printf("A 已 FOR UPDATE 锁住 id=43210（version=%d），未提交\n", locked.Version)
	must(sb.Exec("BEGIN").Error)
	start := time.Now()
	err = sb.Raw("SELECT id, status, version FROM orders251 WHERE id=43210 FOR UPDATE").Scan(&locked).Error
	fmt.Printf("B 等待 %.1fs 后报错：%v\n", time.Since(start).Seconds(), err)
	must(sb.Exec("ROLLBACK").Error)
	must(sa.Exec("COMMIT").Error)
	must(sb.Exec("BEGIN").Error)
	must(sb.Raw("SELECT id, status, version FROM orders251 WHERE id=43210 FOR UPDATE").Scan(&locked).Error)
	must(sb.Exec("COMMIT").Error)
	current(db, "A 提交后 B 重试 FOR UPDATE 成功")

	// 可退：把实验行恢复初值；不删表、不删库
	reset(db)
	current(db, "已回滚到初值")
}
