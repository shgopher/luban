// 原理版：四层洋葱，仓储用真实文件（JSONL），不用内存 map、不用伪码。
// 中枢是领域模型与领域服务，外层的文件仓储/通知/入口都只依赖领域定义的接口。
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ===== ① Domain Model：最内圈，只依赖标准库，不认识文件或 JSON 库 =====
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

// Debit / Credit 是不变量：任何入口都绕不过去。校验失败时不改动任何字段。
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

// ===== ② Domain Services：跨实体规则 + 仓储接口都在这一圈 =====
type AccountRepo interface {
	Find(ctx context.Context, id string) (*Account, error)
	Save(ctx context.Context, a *Account) error
}

type FeePolicy struct{ BPS int64 } // 万分比，100 = 1%

func (p FeePolicy) Fee(amount int64) int64 { return amount * p.BPS / 10000 }

// Transfer 跨两个聚合，放不进单个 Account：转出方扣「本金 + 手续费」，收款方只收本金。
// 校验与扣款都在 Credit 之前完成，失败时双方都不变。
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

// ===== ③ Application Services：一次用例的编排，只做「取、调、存、发」 =====
type Notifier interface{ Notify(ctx context.Context, userID, msg string) error }

type TransferCommand struct {
	FromID, ToID string
	Amount       int64
}

type TransferResult struct {
	FromBalance, ToBalance, Fee int64
}

type TransferUseCase struct {
	repo     AccountRepo
	fee      FeePolicy
	notifier Notifier
}

func NewTransferUseCase(repo AccountRepo, fee FeePolicy, n Notifier) *TransferUseCase {
	return &TransferUseCase{repo: repo, fee: fee, notifier: n}
}

func (uc *TransferUseCase) Execute(ctx context.Context, cmd TransferCommand) (TransferResult, error) {
	from, err := uc.repo.Find(ctx, cmd.FromID)
	if err != nil {
		return TransferResult{}, err
	}
	to, err := uc.repo.Find(ctx, cmd.ToID)
	if err != nil {
		return TransferResult{}, err
	}
	fee, err := uc.fee.Transfer(from, to, cmd.Amount) // 业务规则全在领域层
	if err != nil {
		return TransferResult{}, err
	}
	// 真实项目这两次 Save 要在同一事务里；原理版用文件仓储，先顺序落盘，生产版换成真事务。
	if err := uc.repo.Save(ctx, from); err != nil {
		return TransferResult{}, err
	}
	if err := uc.repo.Save(ctx, to); err != nil {
		return TransferResult{}, err
	}
	if err := uc.notifier.Notify(ctx, from.ID, fmt.Sprintf("转出 %d 分，手续费 %d 分", cmd.Amount, fee)); err != nil {
		return TransferResult{from.Balance, to.Balance, fee}, fmt.Errorf("转账成功但通知失败: %w", err)
	}
	return TransferResult{from.Balance, to.Balance, fee}, nil
}

// ===== ④ Infrastructure：最外圈，可整体替换 =====
// fileRepo 把领域对象存成真实文件的一行 JSON（不引 encoding/json 进领域层）。
type fileRepo struct{ path string }

func (r *fileRepo) load(ctx context.Context) (map[string]*Account, error) {
	f, err := os.Open(r.path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := map[string]*Account{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Split(sc.Text(), "|")
		if len(fields) != 3 {
			return nil, fmt.Errorf("坏行：%q", sc.Text())
		}
		var frozen bool
		if fields[2] == "1" {
			frozen = true
		}
		var bal int64
		if _, err := fmt.Sscanf(fields[1], "%d", &bal); err != nil {
			return nil, err
		}
		out[fields[0]] = &Account{ID: fields[0], Balance: bal, Frozen: frozen}
	}
	return out, sc.Err()
}

func (r *fileRepo) Find(ctx context.Context, id string) (*Account, error) {
	data, err := r.load(ctx)
	if err != nil {
		return nil, err
	}
	a, ok := data[id]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	return a, nil
}

func (r *fileRepo) Save(ctx context.Context, a *Account) error {
	data, err := r.load(ctx)
	if err != nil {
		return err
	}
	data[a.ID] = a
	tmp := r.path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	for _, id := range []string{"A", "B", "C", "D"} {
		v := data[id]
		if v == nil {
			continue
		}
		frozen := 0
		if v.Frozen {
			frozen = 1
		}
		fmt.Fprintf(f, "%s|%d|%d\n", v.ID, v.Balance, frozen)
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, r.path)
}

type printNotifier struct{}

func (printNotifier) Notify(_ context.Context, userID, msg string) error {
	fmt.Printf("  [通知] %s: %s\n", userID, msg)
	return nil
}

func main() {
	path := filepath.Join(os.TempDir(), "onion264-accounts.txt")
	seed := "A|90000|0\nB|5000|0\nC|100|1\nD|50|0\n"
	if err := os.WriteFile(path, []byte(seed), 0644); err != nil {
		panic(err)
	}
	repo := &fileRepo{path: path}
	uc := NewTransferUseCase(repo, FeePolicy{BPS: 100}, printNotifier{}) // 100 BPS = 1%

	for _, cmd := range []TransferCommand{
		{FromID: "A", ToID: "B", Amount: 10000},
		{FromID: "C", ToID: "B", Amount: 100},
		{FromID: "D", ToID: "B", Amount: 100},
		{FromID: "A", ToID: "A", Amount: 100},
	} {
		got, err := uc.Execute(context.Background(), cmd)
		if err != nil {
			fmt.Printf("%s → %s 失败：%v\n", cmd.FromID, cmd.ToID, err)
			continue
		}
		fmt.Printf("%s → %s 成功：%s 余额 %d，%s 余额 %d，手续费 %d\n",
			cmd.FromID, cmd.ToID, cmd.FromID, got.FromBalance, cmd.ToID, got.ToBalance, got.Fee)
	}
	fmt.Printf("落盘文件：%s\n", path)
}
