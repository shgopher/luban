package core

import "errors"

type Order struct {
	ID    string
	Items []Item
}

type Item struct {
	Name  string
	Price int64
	Qty   int
}

// Validate 检查订单能不能结算。
func Validate(o Order) error {
	if len(o.Items) == 0 {
		return errors.New("empty order")
	}
	for _, it := range o.Items {
		if it.Price <= 0 || it.Qty <= 0 {
			return errors.New("bad item")
		}
	}
	return nil
}
func Total(o Order) int64 {
	var sum int64
	for _, it := range o.Items {
		sum += it.Price * int64(it.Qty)
	}
	return sum
}
