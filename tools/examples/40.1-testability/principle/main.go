package main

import (
	"errors"
	"fmt"
	"math"
	"time"
)

// fee 只做一件事：把金额和费率变成手续费，不读数据库、不看时钟、不发请求。
func fee(amount int64, rate float64) int64 {
	return int64(math.Round(float64(amount) * rate))
}

// Clock 把「现在几点」变成一个可替换的输入。
type Clock interface{ Now() time.Time }

// Gateway 把「去支付平台扣款」变成一个可替换的输入。
type Gateway interface {
	Charge(orderID string, amount int64) (txnID string, err error)
}

type PaidOrder struct {
	OrderID string
	TxnID   string
	Amount  int64
	PaidAt  time.Time
}

type PaymentService struct {
	clock   Clock
	gateway Gateway
}

func NewPaymentService(clock Clock, gateway Gateway) *PaymentService {
	return &PaymentService{clock: clock, gateway: gateway}
}

func (s *PaymentService) Pay(orderID string, amount int64, rate float64) (PaidOrder, error) {
	if amount <= 0 {
		return PaidOrder{}, errors.New("金额必须大于 0")
	}
	total := amount + fee(amount, rate)
	txnID, err := s.gateway.Charge(orderID, total)
	if err != nil {
		return PaidOrder{}, err
	}
	return PaidOrder{OrderID: orderID, TxnID: txnID, Amount: total, PaidAt: s.clock.Now()}, nil
}

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

type fakeGateway struct {
	charges []int64
	err     error
}

func (g *fakeGateway) Charge(orderID string, amount int64) (string, error) {
	g.charges = append(g.charges, amount)
	if g.err != nil {
		return "", g.err
	}
	return "txn-" + orderID, nil
}

func main() {
	clk := fixedClock{t: time.Date(2026, 10, 24, 15, 0, 0, 0, time.UTC)}
	gw := &fakeGateway{}
	svc := NewPaymentService(clk, gw)

	got, err := svc.Pay("A1001", 1000, 0.1)
	if err != nil {
		fmt.Println("err:", err)
		return
	}
	fmt.Printf("PaidOrder: %s %s %d %s\n", got.OrderID, got.TxnID, got.Amount, got.PaidAt.Format(time.RFC3339))
	fmt.Println("实际扣款金额:", gw.charges[0])
}
