package billing

// 财务上下文里 AccountID 是合法词；它不该被交易上下文的禁用词表误伤。
type Payer struct{ AccountID string }

func Bill(payer Payer) string { return payer.AccountID }
