// 原理版：上游 v1/v2 两种格式 → 同一个领域模型。
// 重点不是解析字符串，而是「领域代码不看上游字段」。
package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// 领域模型：只认「分 + 币种」，不认识任何上游字段
type Money struct {
	Cents    int64
	Currency string
}

type Account struct {
	ID      string
	Balance Money
}

func (a *Account) Charge(m Money) (Money, error) {
	if m.Currency != a.Balance.Currency {
		return Money{}, errors.New("币种不一致")
	}
	if a.Balance.Cents < m.Cents {
		return Money{}, errors.New("余额不足")
	}
	a.Balance.Cents -= m.Cents
	return a.Balance, nil
}

// 上游两种格式
type LegacyV1 struct {
	ID       string
	Balance  string // "1,234.50"
	Currency string
}

type LegacyV2 struct {
	ID           string
	BalanceCents int64
	Currency     string
}

// ACL：唯一知道上游格式的地方
func translateV1(in LegacyV1) (Account, error) {
	cents, err := parseYuanToCents(in.Balance)
	if err != nil {
		return Account{}, fmt.Errorf("acl v1: %q: %w", in.Balance, err)
	}
	if in.Currency != "CNY" {
		return Account{}, fmt.Errorf("acl v1: 不支持的币种 %q", in.Currency)
	}
	return Account{ID: in.ID, Balance: Money{Cents: cents, Currency: in.Currency}}, nil
}

func translateV2(in LegacyV2) (Account, error) {
	if in.Currency != "CNY" {
		return Account{}, fmt.Errorf("acl v2: 不支持的币种 %q", in.Currency)
	}
	if in.BalanceCents < 0 {
		return Account{}, errors.New("acl v2: 余额为负")
	}
	return Account{ID: in.ID, Balance: Money{Cents: in.BalanceCents, Currency: in.Currency}}, nil
}

// parseYuanToCents：用整数分算钱，不用 float
func parseYuanToCents(s string) (int64, error) {
	s = strings.ReplaceAll(strings.TrimSpace(s), ",", "")
	neg := false
	if strings.HasPrefix(s, "-") {
		neg, s = true, s[1:]
	}
	yuan, frac, _ := strings.Cut(s, ".")
	if frac == "" {
		frac = "00"
	}
	if len(frac) > 2 {
		return 0, errors.New("精度超过 2 位小数")
	}
	for len(frac) < 2 {
		frac += "0"
	}
	y, err := strconv.ParseInt(yuan, 10, 64)
	if err != nil {
		return 0, err
	}
	f, err := strconv.ParseInt(frac, 10, 64)
	if err != nil {
		return 0, err
	}
	cents := y*100 + f
	if neg {
		cents = -cents
	}
	return cents, nil
}

func main() {
	fmt.Println("=== 手算对齐：1,234.50 → 1234*100+50 = 123450 分 ===")
	fmt.Println("=== 上游 v1（字符串金额）===")
	for _, in := range []LegacyV1{
		{ID: "A-1", Balance: "1,234.50", Currency: "CNY"},
		{ID: "A-3", Balance: "1.234", Currency: "CNY"},
	} {
		acc, err := translateV1(in)
		if err != nil {
			fmt.Printf("%s -> ACL 拒绝: %v\n", in.ID, err)
			continue
		}
		fmt.Printf("%s -> %d 分 %s\n", acc.ID, acc.Balance.Cents, acc.Balance.Currency)
		if left, err := acc.Charge(Money{Cents: 9999, Currency: "CNY"}); err != nil {
			fmt.Printf("   Charge(99.99) 被拒绝: %v\n", err)
		} else {
			fmt.Printf("   Charge(99.99) 后余额 %d 分\n", left.Cents)
		}
	}

	fmt.Println("\n=== 上游 v2（int 分，字段改名）===")
	for _, in := range []LegacyV2{
		{ID: "A-1", BalanceCents: 123450, Currency: "CNY"},
		{ID: "A-9", BalanceCents: 100, Currency: "USD"},
	} {
		acc, err := translateV2(in)
		if err != nil {
			fmt.Printf("%s -> ACL 拒绝: %v\n", in.ID, err)
			continue
		}
		fmt.Printf("%s -> %d 分 %s\n", acc.ID, acc.Balance.Cents, acc.Balance.Currency)
	}
	fmt.Println("\n结论：Account / Money / Charge 在两次上游升级中改动 0 行")
}
