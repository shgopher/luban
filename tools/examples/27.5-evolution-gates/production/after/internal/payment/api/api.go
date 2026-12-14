package api

// Fee 是支付模块对外暴露的唯一入口。
func Fee(level string) string { return "fee:" + level }
