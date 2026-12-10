// 原理版：把“谁能对什么做什么、能作用到哪些行”压成策略数据，
// 判定函数只做一次线性扫描；矩阵和 diff 都从同一份策略生成。
// 它不连数据库、不连 casbin、不缓存，只回答“规则长什么样、怎么判”。
package main

import "fmt"

type Scope int

const ( // 数据范围由小到大
	Self Scope = iota
	Dept
	DeptSub
	Tenant
	Global
)

func (s Scope) String() string {
	return [...]string{"本人", "本部门", "本部门及下级", "整租户", "平台级"}[s]
}

// 一条策略 = 角色 × 操作 × 资源类型 × 数据范围
type Policy struct {
	Role, Action, ResType string
	Scope                 Scope
}

type Subject struct {
	UID, Dept, Tenant string
	Roles             []string
}
type Resource struct{ Type, Owner, Dept, Tenant string }

var policies = []Policy{
	{"employee", "order:read", "order", Self},
	{"employee", "invoice:read", "invoice", Self},
	{"manager", "order:read", "order", DeptSub},
	{"manager", "order:update", "order", DeptSub},
	{"manager", "order:refund", "order", Dept},
	{"finance", "invoice:read", "invoice", Tenant},
	{"finance", "order:read", "order", Tenant},
	{"admin", "user:disable", "user", Tenant},
}

func covers(scope Scope, s Subject, r Resource) bool {
	if s.Tenant != r.Tenant { // 租户不匹配，任何 scope 都不放行
		return false
	}
	switch scope {
	case Self:
		return s.UID == r.Owner
	case Dept, DeptSub:
		return s.Dept == r.Dept // 真实实现要查部门树闭包
	case Tenant, Global:
		return true
	}
	return false
}

func decide(s Subject, action string, r Resource) (bool, string) {
	for _, p := range policies {
		for _, role := range s.Roles {
			if p.Role == role && p.Action == action && p.ResType == r.Type && covers(p.Scope, s, r) {
				return true, fmt.Sprintf("%s 的 %q（%s）覆盖该资源", role, p.Action, p.Scope)
			}
		}
	}
	return false, "无匹配且覆盖的策略"
}

var roles = []string{"employee", "manager", "finance", "admin"}
var actions = []string{"order:read", "order:update", "order:refund", "invoice:read", "user:disable"}

// cell 返回矩阵里一格的值；同一角色对同一动作只取一条策略（真实实现要处理冲突）
func cell(ps []Policy, role, action string) (Scope, bool) {
	for _, p := range ps {
		if p.Role == role && p.Action == action {
			return p.Scope, true
		}
	}
	return Self, false
}

func printMatrix(ps []Policy) {
	fmt.Print("| 角色 |")
	for _, a := range actions {
		fmt.Printf(" %s |", a)
	}
	fmt.Println("\n|---|---|---|---|---|---|")
	for _, role := range roles {
		fmt.Printf("| %s ", role)
		for _, a := range actions {
			if sc, ok := cell(ps, role, a); ok {
				fmt.Printf("| %s ", sc)
			} else {
				fmt.Printf("| · ")
			}
		}
		fmt.Println("|")
	}
}

func main() {
	printMatrix(policies)

	me := Subject{UID: "u-alice", Dept: "d-east", Tenant: "t-001", Roles: []string{"manager"}}
	cases := []struct {
		name string
		act  string
		res  Resource
		want bool
	}{
		{"本部门订单", "order:read", Resource{"order", "u-bob", "d-east", "t-001"}, true},
		{"别部门订单", "order:read", Resource{"order", "u-carol", "d-west", "t-001"}, false},
		{"本人订单退款", "order:refund", Resource{"order", "u-alice", "d-east", "t-001"}, true},
		{"同部门他人订单退款（部门级授权 = 过宽）", "order:refund", Resource{"order", "u-bob", "d-east", "t-001"}, true},
		{"跨租户", "order:read", Resource{"order", "u-bob", "d-east", "t-002"}, false},
		{"没授权的动作", "user:disable", Resource{"user", "u-bob", "d-east", "t-001"}, false},
	}
	// 本部门及下级那条策略的边界：covers 里 DeptSub 只比一级，所以它和 Dept 等价
	fmt.Println("\n| 用例 | 期望 | 实际 | 命中策略 / 拒绝原因 |")
	fmt.Println("|---|---|---|---|")
	for _, c := range cases {
		got, why := decide(me, c.act, c.res)
		mark := "✅"
		if got != c.want {
			mark = "❌"
		}
		fmt.Printf("| %s %s | %v | %v | %s |\n", mark, c.name, c.want, got, why)
	}

	// 矩阵的价值在 diff：策略每变一次，就把“谁的权限变大了”打出来
	before := policies
	after := append(append([]Policy{}, policies...), Policy{"manager", "invoice:read", "invoice", Dept})
	fmt.Println("\n变更：manager 新增 invoice:read / 本部门（v1 -> v2）")
	fmt.Println("| 角色 | 动作 | v1 | v2 | 方向 |")
	fmt.Println("|---|---|---|---|---|")
	for _, r := range roles {
		for _, a := range actions {
			b, okB := cell(before, r, a)
			af, okA := cell(after, r, a)
			if !okB && !okA {
				continue
			}
			if okB == okA && b == af {
				continue
			}
			dir := "新增"
			if okB && !okA {
				dir = "回收"
			} else if okB && okA {
				dir = "扩大"
				if af < b {
					dir = "收窄"
				}
			}
			bs, as := "·", "·"
			if okB {
				bs = b.String()
			}
			if okA {
				as = af.String()
			}
			fmt.Printf("| %s | %s | %s | %s | %s |\n", r, a, bs, as, dir)
		}
	}
}
