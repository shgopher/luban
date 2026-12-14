package order

import (
	"example.com/app27/common"
	paymentapi "example.com/app27/payment/api"
	userapi "example.com/app27/user/api"
)

// Check 只走公开 API：模型转换在边界处做，不碰对方的表与 internal。
func Check(vipID string) bool {
	return userapi.Level(vipID) > 0 && common.IsProd() && paymentapi.Ready()
}
