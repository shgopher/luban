package main

// discount 是一档规则的参数。rate 是百分比（90 = 打九折），off 是满减金额，
// min 是满减门槛。三个 int 都不大，这样后面才能看清「装箱」到底装了什么。
type discount struct{ rate, off, min int }

// cfg 模拟运营下发的规则表：加一档只动这里，不动代码。
var cfg = map[string]discount{
	"normal": {rate: 100},
	"vip":    {rate: 90},
	"svip":   {rate: 80},
	"promo":  {rate: 100, off: 30, min: 200},
}

// priceIfElse 是「不隔离变化点」的写法：档位和算法都焊在 switch 里。
func priceIfElse(kind string, amount int) int {
	switch kind {
	case "normal":
		return amount
	case "vip":
		return amount * 90 / 100
	case "svip":
		return amount * 80 / 100
	case "promo":
		if amount >= 200 {
			return amount - 30
		}
		return amount
	}
	return amount
}

// ruleFunc 把变化点收成一个签名：调用方只认识 func(int) int。
type ruleFunc func(amount int) int

// buildFuncRules 在启动期把配置翻译成函数，之后每次结算只剩一次函数调用。
func buildFuncRules(cfg map[string]discount) map[string]ruleFunc {
	out := make(map[string]ruleFunc, len(cfg))
	for kind, d := range cfg {
		out[kind] = func(a int) int { // 闭包捕获 d 的副本，之后改 cfg 不影响已装配的规则
			if d.min > 0 && a < d.min {
				return a
			}
			return a*d.rate/100 - d.off
		}
	}
	return out
}

// Rule 是「升一档」的写法：变化点从签名变成了方法集。
type Rule interface {
	Apply(amount int) int
}

// rateRule 有字段，所以放进接口时数据得逃到堆上；这一点在基准里能测出 24 B/op。
type rateRule struct{ rate, off, min int }

func (r rateRule) Apply(a int) int {
	if r.min > 0 && a < r.min {
		return a
	}
	return a*r.rate/100 - r.off
}

func buildIfaceRules(cfg map[string]discount) map[string]Rule {
	out := make(map[string]Rule, len(cfg))
	for kind, d := range cfg {
		out[kind] = rateRule{rate: d.rate, off: d.off, min: d.min}
	}
	return out
}

// NewRule 每次调用现造一个接口值，模拟「规则参数来自请求」的情形。
func NewRule(rate int) Rule { return rateRule{rate: rate} }
