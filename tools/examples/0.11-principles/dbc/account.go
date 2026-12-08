package dbc

import "errors"

var (
	errNegative = errors.New("initial balance < 0")
	errInvalid  = errors.New("invalid withdraw")
)

// Account 的不变式：balance >= 0。
type Account struct{ balance int }

// NewAccount 是守门人：先验条件不满足就不返回对象。
func NewAccount(v int) (*Account, error) {
	if v < 0 {
		return nil, errNegative
	}
	return &Account{balance: v}, nil
}

func (a *Account) Withdraw(n int) error {
	if n <= 0 || n > a.balance {
		return errInvalid
	}
	a.balance -= n
	return nil
}

func (a *Account) Balance() int { return a.balance }
