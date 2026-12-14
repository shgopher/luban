package domainafter

// 改造后：经 ACL 翻译，领域层只认自己的名字和单位。
type Order struct {
	Frozen      bool
	AmountCents int64
}
