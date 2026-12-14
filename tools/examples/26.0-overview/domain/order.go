package domain

// Level 是会员等级：0 普通，1 银卡（92 折），2 金卡（85 折）。
type Level int

const (
	Normal Level = iota
	Silver
	Gold
)

// Order 只装业务事实，不认识数据库、HTTP 或任何具体库。
type Order struct {
	ID      string
	Amount  int // 单位：分
	Level   Level
	Payable int // 单位：分
}

// Price 是「会员等级决定应付金额」这条规则，变化原因只有业务规则。
func Price(o Order) Order {
	switch o.Level {
	case Gold:
		o.Payable = o.Amount * 85 / 100
	case Silver:
		o.Payable = o.Amount * 92 / 100
	default:
		o.Payable = o.Amount
	}
	return o
}
