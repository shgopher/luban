package main

import (
	"errors"
	"testing"
	"time"
)

func TestFee(t *testing.T) {
	cases := []struct {
		amount int64
		rate   float64
		want   int64
	}{
		{1000, 0.1, 100},
		{0, 0.1, 0},
		{999, 0.006, 6},
		{100, 0, 0},
	}
	for _, c := range cases {
		if got := fee(c.amount, c.rate); got != c.want {
			t.Fatalf("fee(%d, %v) = %d, want %d", c.amount, c.rate, got, c.want)
		}
	}
}

func TestPayUsesInjectedClock(t *testing.T) {
	want := time.Date(2026, 10, 24, 15, 0, 0, 0, time.UTC)
	svc := NewPaymentService(fixedClock{t: want}, &fakeGateway{})

	got, err := svc.Pay("A1001", 1000, 0.1)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !got.PaidAt.Equal(want) {
		t.Fatalf("PaidAt = %v, want %v", got.PaidAt, want)
	}
	if got.Amount != 1100 {
		t.Fatalf("Amount = %d, want 1100", got.Amount)
	}
}

func TestPayPropagatesGatewayError(t *testing.T) {
	gw := &fakeGateway{err: errors.New("网关超时")}
	svc := NewPaymentService(fixedClock{t: time.Unix(0, 0)}, gw)

	if _, err := svc.Pay("A1001", 1000, 0.1); err == nil {
		t.Fatal("期望返回错误，实际 nil")
	}
}

func TestPayRejectsNonPositiveAmount(t *testing.T) {
	gw := &fakeGateway{}
	svc := NewPaymentService(fixedClock{t: time.Unix(0, 0)}, gw)

	if _, err := svc.Pay("A1001", 0, 0.1); err == nil {
		t.Fatal("期望返回错误，实际 nil")
	}
	if len(gw.charges) != 0 {
		t.Fatalf("非法金额不应调用网关，实际调用 %d 次", len(gw.charges))
	}
}
