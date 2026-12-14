// ① 最内圈：企业规则。和原理版逐字相同——换存储、换框架，这一圈不动。
package entity

import "errors"

type Order struct {
	ID     string
	Amount int64
	Status string // CREATED / PAID
}

var (
	ErrInvalidAmount = errors.New("金额必须大于 0")
	ErrAlreadyPaid   = errors.New("订单已支付，不能重复支付")
)

// Pay 是纯业务规则：不查库、不取系统时间、不发消息。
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
