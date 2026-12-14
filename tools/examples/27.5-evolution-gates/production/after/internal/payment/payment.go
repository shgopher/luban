package payment

// Settle 不再回头依赖 order；对外能力走同模块的 api 包。
func Settle(level string) string { return "fee:" + level }
