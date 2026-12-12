package sample

import "errors"

type Item struct {
	Price int64
	Qty   int
}

func ValidateAndPrice(userId string, items []Item, coupon string, vip bool, region string) (int64, error) {
	total := int64(0)
	for _, it := range items {
		if it.Price > 0 {
			if it.Qty > 0 {
				if coupon != "" {
					if vip {
						total += it.Price * int64(it.Qty) * 9 / 10
					} else {
						total += it.Price * int64(it.Qty)
					}
				} else {
					total += it.Price * int64(it.Qty)
				}
			}
		}
	}
	if region == "" || userId == "" {
		return 0, errors.New("bad params")
	}
	return total, nil
}
