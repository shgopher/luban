package order

import (
	"strings"

	"example.com/app27/common"
	"example.com/app27/payment"
	"example.com/app27/user/internal"
)

// Check 直接读用户模块的 internal 实现，还跨模块拼了一条 SQL。
func Check(vipID string) bool {
	q := "SELECT level FROM user_vip WHERE id = " + vipID
	_ = q
	_ = strings.TrimSpace(vipID)
	return model.Level(vipID) > 0 && common.IsProd() && payment.Ready()
}
