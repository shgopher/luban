package sample

import "errors"

var errBadParams = errors.New("bad params")

// Item 是一件待计价商品，价格以分为单位。
type Item struct {
	Price int64
	Qty   int
}
