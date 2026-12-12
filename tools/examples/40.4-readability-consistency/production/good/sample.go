// Package sample 演示一份四个可读性维度全部达标的函数。
package sample

func validateAndPrice(userID string, items []Item, coupon string, vip bool, region string) (int64, error) {
	if region == "" || userID == "" {
		return 0, errBadParams
	}
	total := int64(0)
	for _, it := range items {
		if it.Price <= 0 || it.Qty <= 0 {
			continue
		}
		line := it.Price * int64(it.Qty)
		if coupon != "" && vip {
			line = line * 9 / 10
		}
		total += line
	}
	return total, nil
}
