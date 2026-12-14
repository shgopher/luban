// ① 最内圈：企业规则。这里只允许 import 标准库，连「存储」「HTTP」都没有概念。
package entity

import "errors"

// Order 是业务对象本身。注意它没有任何 gorm / json tag——那是外圈的事。
type Order struct {
	ID     string
	Amount int64 // 单位：分
	Status string // CREATED / PAID
}

var (
	ErrInvalidAmount = errors.New("金额必须大于 0")
	ErrAlreadyPaid   = errors.New("订单已支付，不能重复支付")
)

// Pay 是纯业务规则：不改自己以外的任何东西，不查库、不取时间、不发消息。
func (o *Order) Pay() error {
	if o.Amount <= 0 {
		return ErrInvalidAmount
	}
	if o.Status == "PAID" {
		return ErrAlreadyPaid
	}
	o.Status = "PAID"
	return nil
}
