package domainbefore

// 改造前：直接从旧表拷贝字段，旧概念渗进领域层。
type Order struct {
	STAT     int
	AMT_UNIT int
}
