package main

import (
	"errors"
	"fmt"
)

var (
	errRisk  = errors.New("风控拒绝")
	errStock = errors.New("库存不足")
)

// 五个子系统，各自只干一件事，都不导出给调用方。
type inventory struct{ stock map[string]int }

func (i *inventory) Reserve(sku string, qty int) error {
	if i.stock[sku] < qty {
		return errStock
	}
	i.stock[sku] -= qty
	return nil
}

type pricing struct{}

func (pricing) Quote(qty int) int { return 99 * qty }

type risk struct{}

func (risk) Check(sku string) error {
	if sku == "gun" {
		return errRisk
	}
	return nil
}

type payment struct{ n int }

func (p *payment) Charge(amount int) string {
	p.n++
	return fmt.Sprintf("pay-%d", p.n)
}

type notifier struct{ n int }

func (n *notifier) Send(order string) { n.n++ }

// orderFacade 只做编排：风控 → 报价 → 锁库存 → 支付 → 发消息。
// 业务规则留在子系统里，这里只有顺序。
type orderFacade struct {
	inv  *inventory
	risk risk
	pay  *payment
	msg  *notifier
}

func newOrderFacade() *orderFacade {
	return &orderFacade{
		inv: &inventory{stock: map[string]int{"book": 10, "gun": 10}},
		pay: &payment{},
		msg: &notifier{},
	}
}

func (f *orderFacade) Place(sku string, qty int) (string, error) {
	if err := f.risk.Check(sku); err != nil {
		return "", err
	}
	total := pricing{}.Quote(qty)
	if err := f.inv.Reserve(sku, qty); err != nil {
		return "", err
	}
	id := f.pay.Charge(total)
	f.msg.Send(id)
	return fmt.Sprintf("order=%s total=%d stock_left=%d msg=%d", id, total, f.inv.stock[sku], f.msg.n), nil
}
