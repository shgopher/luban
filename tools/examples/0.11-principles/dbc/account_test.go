package dbc

import "testing"

func TestAccountInvariant(t *testing.T) {
	a, err := NewAccount(100)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Withdraw(30); err != nil {
		t.Fatal(err)
	}
	if got := a.Balance(); got != 70 {
		t.Fatalf("balance=%d, want 70", got)
	}
	// 错误路径不得改动余额。
	if err := a.Withdraw(1000); err == nil {
		t.Fatal("want error")
	}
	if got := a.Balance(); got != 70 {
		t.Fatalf("error path changed balance: %d", got)
	}
}
