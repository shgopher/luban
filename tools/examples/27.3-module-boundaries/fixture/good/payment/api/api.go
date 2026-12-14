package api

// Ready 支付模块对外的只读状态，不再回调 order。
func Ready() bool { return true }
