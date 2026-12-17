package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type User struct {
	ID   uint   `gorm:"primaryKey"`
	Name string `gorm:"size:64;not null"`
}

func (User) TableName() string { return "uc_user" }

type Secret struct {
	ID     uint   `gorm:"primaryKey"`
	UserID uint   `gorm:"not null"`
	Name   string `gorm:"size:64;not null"`
}

func (Secret) TableName() string { return "uc_secret" }

type txKey struct{}

// Store：和正文一样，Core(ctx) 先看 ctx 里有没有 tx，有就用、没有就用根连接。
type Store struct{ core *gorm.DB }

func (s *Store) Core(ctx context.Context) *gorm.DB {
	if tx, ok := ctx.Value(txKey{}).(*gorm.DB); ok {
		return tx
	}
	return s.core
}

// TX：普通用户要的写法——事务对象塞进 ctx，子函数签名不变。
func (s *Store) TX(ctx context.Context, fn func(ctx context.Context) error) error {
	return s.core.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(context.WithValue(ctx, txKey{}, tx))
	})
}

func (s *Store) CreateUser(ctx context.Context, name string) (*User, error) {
	u := &User{Name: name}
	return u, s.Core(ctx).WithContext(ctx).Create(u).Error
}

func (s *Store) CreateSecret(ctx context.Context, userID uint, name string) (*Secret, error) {
	sec := &Secret{UserID: userID, Name: name}
	return sec, s.Core(ctx).WithContext(ctx).Create(sec).Error
}

func mustDSN() string {
	if dsn := os.Getenv("LUBAN2410_DSN"); dsn != "" {
		return dsn
	}
	return "root:luban2410@tcp(127.0.0.1:13410)/luban2410?parseTime=true"
}

func openDB() *gorm.DB {
	db, err := gorm.Open(mysql.Open(mustDSN()), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		panic(fmt.Sprintf("连接 MySQL 失败: %v", err))
	}
	return db
}

func reset(db *gorm.DB) {
	db.Exec("DROP TABLE IF EXISTS uc_secret")
	db.Exec("DROP TABLE IF EXISTS uc_user")
	// 用 CHECK 让第二步的插入真实失败（MySQL 8.0.16+ 才真正校验 CHECK）
	if err := db.Exec(`CREATE TABLE uc_user (
		id BIGINT AUTO_INCREMENT PRIMARY KEY,
		name VARCHAR(64) NOT NULL
	) ENGINE=InnoDB`).Error; err != nil {
		panic(err)
	}
	if err := db.Exec(`CREATE TABLE uc_secret (
		id BIGINT AUTO_INCREMENT PRIMARY KEY,
		user_id BIGINT NOT NULL,
		name VARCHAR(64) NOT NULL,
		UNIQUE KEY uk_secret_name (name),
		CONSTRAINT chk_secret_name CHECK (name <> '')
	) ENGINE=InnoDB`).Error; err != nil {
		panic(err)
	}
}

func counts(db *gorm.DB) (users, secrets int64) {
	db.Model(&User{}).Count(&users)
	db.Model(&Secret{}).Count(&secrets)
	return
}

func activeTrx(db *gorm.DB) int64 {
	var n int64
	db.Raw("SELECT COUNT(*) FROM information_schema.innodb_trx WHERE trx_mysql_thread_id <> CONNECTION_ID()").Scan(&n)
	return n
}

func scenario1(ctx context.Context, s *Store) {
	// 正确：两步都走同一个 ctx 里的 tx；第二步因 CHECK 真实失败 → 两条都回滚
	err := s.TX(ctx, func(ctx context.Context) error {
		u, err := s.CreateUser(ctx, "alice")
		if err != nil {
			return err
		}
		_, err = s.CreateSecret(ctx, u.ID, "") // 空名触发 chk_secret_name
		return err
	})
	users, secrets := counts(s.core)
	fmt.Printf("[1] 正确：ctx 传 tx\n    Err=%v\n    uc_user=%d 行, uc_secret=%d 行（两条全回滚）\n", err, users, secrets)
}

func scenario2(ctx context.Context, s *Store) {
	// 失败路径①：子函数把 ctx 换成 Background → 走根连接，独立提交
	err := s.TX(ctx, func(ctx context.Context) error {
		u, err := s.CreateUser(ctx, "bob")
		if err != nil {
			return err
		}
		// 真实代码里常是忘了传 ctx / goroutine 里新建了 ctx
		_, err = s.CreateSecret(context.Background(), u.ID, "bob-key")
		if err != nil {
			return err
		}
		return errors.New("模拟第二步业务校验失败，事务应回滚")
	})
	users, secrets := counts(s.core)
	var sec Secret
	s.core.Order("id").Last(&sec)
	fmt.Printf("[2] 失败路径①：子函数换成 context.Background()\n    Err=%v\n    uc_user=%d 行, uc_secret=%d 行（孤儿：name=%s, user_id=%d）\n",
		err, users, secrets, sec.Name, sec.UserID)
}

func scenario3(db *gorm.DB) {
	// 失败路径②：手动事务遇到 panic 没 defer Rollback → 事务悬挂
	tx := db.Begin()
	if tx.Error != nil {
		panic(tx.Error)
	}
	tx.Create(&User{Name: "carol"})
	func() {
		defer func() {
			if r := recover(); r != nil {
				fmt.Printf("[3] 失败路径②：捕获 panic=%v（没有 defer Rollback）\n", r)
			}
		}()
		panic("panic between writes")
	}()
	leaked := activeTrx(db)
	var users int64
	db.Model(&User{}).Count(&users)
	fmt.Printf("    活跃事务=%d（information_schema.innodb_trx）, uc_user=%d 行（未提交不可见）\n", leaked, users)
	// 可退：显式回滚，连接归还
	if err := tx.Rollback().Error; err != nil {
		panic(err)
	}
	fmt.Printf("    显式 Rollback 后 活跃事务=%d（连接归还）\n", activeTrx(db))
}

func main() {
	cleanup := flag.Bool("cleanup", false, "删掉演示表，恢复干净状态")
	dry := flag.Bool("dry-run", false, "只打印将执行的动作，不写库")
	flag.Parse()

	if *dry {
		fmt.Println("dry-run：不连库，只打印将执行的动作（0 行改动）")
		fmt.Println("  ① 正确：TX + ctx 传 tx，第二步 CHECK 失败 → 两条回滚")
		fmt.Println("  ② 失败路径①：子函数 context.Background() → 孤儿 secret 提交")
		fmt.Println("  ③ 失败路径②：手动 tx panic 且未 Rollback → innodb_trx 悬挂 1 条")
			return
	}

	db := openDB()
	sqlDB, _ := db.DB()
	defer sqlDB.Close()

	if *cleanup {
		db.Exec("DROP TABLE IF EXISTS uc_secret")
		db.Exec("DROP TABLE IF EXISTS uc_user")
		fmt.Println("cleanup：已删除演示表 uc_user、uc_secret")
		return
	}

	ctx := context.Background()
	var v string
	db.Raw("SELECT VERSION()").Scan(&v)
	fmt.Printf("环境：MySQL %s · GORM v1.31.2 · go-sql-driver/mysql v1.9.3\n", v)

	reset(db)
	s := &Store{core: db}

	scenario1(ctx, s)

	reset(db)
	scenario2(ctx, s)

	reset(db)
	scenario3(db)

	users, secrets := counts(db)
	fmt.Printf("[4] 收尾：uc_user=%d 行, uc_secret=%d 行（下一次运行会先 reset）\n", users, secrets)
	fmt.Printf("    活跃事务=%d\n", activeTrx(db))
}
