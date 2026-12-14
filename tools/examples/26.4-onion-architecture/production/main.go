// 生产版：真实 MySQL 8.0.46 + GORM v1.31.2 + 真事务。
// 领域层与原理版逐字相同：不出现 gorm、SQL、context.WithValue；事务边界由应用层的 UnitOfWork 决定。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// ===== ① Domain Model：最内圈，只依赖标准库 =====
type Account struct {
	ID      string
	Balance int64 // 分
	Frozen  bool
}

var (
	ErrInvalidAmt   = errors.New("金额必须大于 0")
	ErrFrozen       = errors.New("账户已冻结")
	ErrInsufficient = errors.New("余额不足")
	ErrSelfTransfer = errors.New("不能给自己转账")
	ErrNotFound     = errors.New("账户不存在")
)

func (a *Account) Debit(amount int64) error {
	if amount <= 0 {
		return ErrInvalidAmt
	}
	if a.Frozen {
		return ErrFrozen
	}
	if a.Balance < amount {
		return ErrInsufficient
	}
	a.Balance -= amount
	return nil
}

func (a *Account) Credit(amount int64) { a.Balance += amount }

// ===== ② Domain Services：跨实体规则 + 仓储接口 =====
type AccountRepo interface {
	Find(ctx context.Context, id string) (*Account, error)
	Save(ctx context.Context, a *Account) error
}

type FeePolicy struct{ BPS int64 }

func (p FeePolicy) Fee(amount int64) int64 { return amount * p.BPS / 10000 }

func (p FeePolicy) Transfer(from, to *Account, amount int64) (int64, error) {
	if from.ID == to.ID {
		return 0, ErrSelfTransfer
	}
	fee := p.Fee(amount)
	if err := from.Debit(amount + fee); err != nil {
		return 0, err
	}
	to.Credit(amount)
	return fee, nil
}

// ===== ③ Application Services：用例编排 + 事务边界 =====
type Notifier interface{ Notify(ctx context.Context, userID, msg string) error }

// UnitOfWork 把「一次用例的多步写库」框进同一事务；接口放在应用层，实现放最外圈。
type UnitOfWork interface {
	Do(ctx context.Context, fn func(ctx context.Context) error) error
}

type TransferCommand struct {
	FromID, ToID string
	Amount       int64
}

type TransferResult struct {
	FromBalance, ToBalance, Fee int64
}

type TransferUseCase struct {
	repo     AccountRepo
	uow      UnitOfWork
	fee      FeePolicy
	notifier Notifier
}

func NewTransferUseCase(repo AccountRepo, uow UnitOfWork, fee FeePolicy, n Notifier) *TransferUseCase {
	return &TransferUseCase{repo: repo, uow: uow, fee: fee, notifier: n}
}

func (uc *TransferUseCase) Execute(ctx context.Context, cmd TransferCommand) (TransferResult, error) {
	var out TransferResult
	err := uc.uow.Do(ctx, func(txCtx context.Context) error {
		from, err := uc.repo.Find(txCtx, cmd.FromID)
		if err != nil {
			return err
		}
		to, err := uc.repo.Find(txCtx, cmd.ToID)
		if err != nil {
			return err
		}
		fee, err := uc.fee.Transfer(from, to, cmd.Amount)
		if err != nil {
			return err
		}
		if err := uc.repo.Save(txCtx, from); err != nil {
			return err
		}
		if err := uc.repo.Save(txCtx, to); err != nil {
			return err
		}
		out = TransferResult{FromBalance: from.Balance, ToBalance: to.Balance, Fee: fee}
		return nil
	})
	if err != nil {
		return TransferResult{}, err
	}
	// 通知在事务提交之后：失败不回滚转账，但要把错误带出去让调用方决定补偿。
	if err := uc.notifier.Notify(ctx, cmd.FromID,
		fmt.Sprintf("转出 %d 分，手续费 %d 分", cmd.Amount, out.Fee)); err != nil {
		return out, fmt.Errorf("转账成功但通知失败: %w", err)
	}
	return out, nil
}

// ===== ④ Infrastructure：最外圈，认识 GORM / MySQL / 日志 =====
// AccountPO 是持久化对象：gorm 标签只出现在这里，领域模型保持干净。
type AccountPO struct {
	ID      string `gorm:"primaryKey;size:32"`
	Balance int64  `gorm:"column:balance"`
	Frozen  bool   `gorm:"column:frozen"`
}

func (AccountPO) TableName() string { return "accounts264" }

type txKey struct{}

type mysqlRepo struct{ db *gorm.DB }

func (r *mysqlRepo) conn(ctx context.Context) *gorm.DB {
	if tx, ok := ctx.Value(txKey{}).(*gorm.DB); ok {
		return tx // 事务内：用同一个 *gorm.DB 句柄
	}
	return r.db
}

func (r *mysqlRepo) Find(ctx context.Context, id string) (*Account, error) {
	var po AccountPO
	// GORM 的 Where(...).First(&po) 对应 SELECT id,balance,frozen FROM accounts264 WHERE id = ? LIMIT 1
	if err := r.conn(ctx).WithContext(ctx).Where("id = ?", id).First(&po).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("%w: %s", ErrNotFound, id)
		}
		return nil, err
	}
	return &Account{ID: po.ID, Balance: po.Balance, Frozen: po.Frozen}, nil
}

func (r *mysqlRepo) Save(ctx context.Context, a *Account) error {
	// 第二笔写失败注入：用来现场证明「两笔 Save 在同一事务里，失败即回滚」。
	if a.ID == "FORCEFAIL" {
		return errors.New("注入的第二笔 Save 失败")
	}
	po := AccountPO{ID: a.ID, Balance: a.Balance, Frozen: a.Frozen}
	return r.conn(ctx).WithContext(ctx).Save(&po).Error
}

type mysqlUOW struct{ db *gorm.DB }

func (u *mysqlUOW) Do(ctx context.Context, fn func(context.Context) error) error {
	return u.db.Transaction(func(tx *gorm.DB) error {
		return fn(context.WithValue(ctx, txKey{}, tx))
	})
}

type printNotifier struct{ fail bool }

func (n printNotifier) Notify(_ context.Context, userID, msg string) error {
	if n.fail {
		return errors.New("通知服务不可达")
	}
	fmt.Printf("  [通知] %s: %s\n", userID, msg)
	return nil
}

func openDB(dsn string) (*gorm.DB, error) {
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		return nil, err
	}
	if err := db.AutoMigrate(&AccountPO{}); err != nil {
		return nil, err
	}
	return db, nil
}

func seed(db *gorm.DB) error {
	rows := []AccountPO{
		{ID: "A", Balance: 90000},
		{ID: "B", Balance: 5000},
		{ID: "C", Balance: 100, Frozen: true},
		{ID: "D", Balance: 50},
		{ID: "FORCEFAIL", Balance: 5000},
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("DELETE FROM accounts264").Error; err != nil {
			return err
		}
		for _, r := range rows {
			if err := tx.Create(&r).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func show(db *gorm.DB) error {
	var rows []AccountPO
	if err := db.Order("id").Find(&rows).Error; err != nil {
		return err
	}
	for _, r := range rows {
		fmt.Printf("  %s balance=%d frozen=%v\n", r.ID, r.Balance, r.Frozen)
	}
	return nil
}

func main() {
	dsn := flag.String("dsn", "root:example@tcp(127.0.0.1:56399)/onion264?charset=utf8mb4&parseTime=True&loc=Local", "MySQL DSN")
	caseName := flag.String("case", "seed", "seed|normal|frozen|insufficient|self|missing|rollback|notify-fail|show|dry-run")
	flag.Parse()

	db, err := openDB(*dsn)
	if err != nil {
		fmt.Fprintf(os.Stderr, "连接数据库失败：%v\n", err)
		os.Exit(2)
	}
	sqlDB, _ := db.DB()
	defer sqlDB.Close()

	if *caseName == "seed" {
		if err := seed(db); err != nil {
			fmt.Fprintf(os.Stderr, "seed 失败：%v\n", err)
			os.Exit(3)
		}
		fmt.Println("seed 完成，5 个账户恢复到初始值")
		return
	}
	if *caseName == "show" {
		if err := show(db); err != nil {
			fmt.Fprintf(os.Stderr, "show 失败：%v\n", err)
			os.Exit(3)
		}
		return
	}

	uc := NewTransferUseCase(&mysqlRepo{db: db}, &mysqlUOW{db: db}, FeePolicy{BPS: 100},
		printNotifier{fail: *caseName == "notify-fail"})

	var cmd TransferCommand
	switch *caseName {
	case "normal":
		cmd = TransferCommand{FromID: "A", ToID: "B", Amount: 10000}
	case "frozen":
		cmd = TransferCommand{FromID: "C", ToID: "B", Amount: 100}
	case "insufficient":
		cmd = TransferCommand{FromID: "D", ToID: "B", Amount: 100}
	case "self":
		cmd = TransferCommand{FromID: "A", ToID: "A", Amount: 100}
	case "missing":
		cmd = TransferCommand{FromID: "X", ToID: "B", Amount: 100}
	case "rollback":
		cmd = TransferCommand{FromID: "A", ToID: "FORCEFAIL", Amount: 10000}
	case "notify-fail":
		cmd = TransferCommand{FromID: "A", ToID: "B", Amount: 10000}
	case "dry-run":
		// dry-run 不碰数据库：只跑领域规则，打印「如果提交会是什么结果」。
		from := &Account{ID: "A", Balance: 90000}
		to := &Account{ID: "B", Balance: 5000}
		fee, err := uc.fee.Transfer(from, to, 10000)
		if err != nil {
			fmt.Fprintf(os.Stderr, "dry-run 校验失败：%v\n", err)
			os.Exit(4)
		}
		fmt.Printf("dry-run：from=%d to=%d fee=%d（未写库）\n", from.Balance, to.Balance, fee)
		return
	default:
		fmt.Fprintf(os.Stderr, "未知 case：%s\n", *caseName)
		os.Exit(64)
	}

	got, err := uc.Execute(context.Background(), cmd)
	fmt.Printf("case=%s from=%s to=%s amount=%d\n", *caseName, cmd.FromID, cmd.ToID, cmd.Amount)
	if err != nil {
		fmt.Printf("  失败：%v\n", err)
	} else {
		fmt.Printf("  成功：from=%d to=%d fee=%d\n", got.FromBalance, got.ToBalance, got.Fee)
	}
	if err := show(db); err != nil {
		fmt.Fprintf(os.Stderr, "show 失败：%v\n", err)
		os.Exit(3)
	}
	if err != nil && !strings.Contains(err.Error(), "通知失败") {
		os.Exit(1)
	}
}
