package api

// Receipt 是支付回执。修复后不再回调 order，切断模块级循环。
type Receipt struct{ OK bool }

func Pay(id int) Receipt { return Receipt{OK: true} }
