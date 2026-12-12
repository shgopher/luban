package main

import (
	"fmt"
	"sort"
)

// method 是一个方法的静态信息：读了哪些字段、调用了哪些同类方法。
// 只要能从 AST 抽到这两样，LCOM4 就能算，不需要运行。
type method struct {
	name   string
	fields []string
	calls  []string
}

type class struct {
	name    string
	fields  []string
	methods []method
}

// lcom4：方法与字段都当节点，方法访问字段连边，方法调用方法连边，
// 连通分量数即 LCOM4。并查集，复杂度近似 O(N)。
func lcom4(c class, useCalls bool) [][]string {
	n := len(c.methods) + len(c.fields)
	parent := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]] // 路径减半
			x = parent[x]
		}
		return x
	}
	union := func(a, b int) {
		if ra, rb := find(a), find(b); ra != rb {
			parent[rb] = ra
		}
	}

	// 统一编号：字段占 [0, F)，方法占 [F, F+M)
	idx := make(map[string]int, n)
	for i, f := range c.fields {
		idx["f:"+f] = i
	}
	for j, m := range c.methods {
		idx["m:"+m.name] = len(c.fields) + j
	}
	for _, m := range c.methods {
		for _, f := range m.fields {
			union(idx["m:"+m.name], idx["f:"+f]) // 方法—字段边
		}
		if useCalls {
			for _, callee := range m.calls {
				union(idx["m:"+m.name], idx["m:"+callee]) // 方法—方法边
			}
		}
	}

	// 按根分组，只报告方法集合（字段不出现，便于直接照抄拆分）
	groups := map[int][]string{}
	for j, m := range c.methods {
		r := find(len(c.fields) + j)
		groups[r] = append(groups[r], m.name)
	}
	out := make([][]string, 0, len(groups))
	for _, g := range groups {
		sort.Strings(g)
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool {
		if len(out[i]) != len(out[j]) {
			return len(out[i]) > len(out[j])
		}
		return out[i][0] < out[j][0]
	})
	return out
}

func report(c class, useCalls bool) {
	comps := lcom4(c, useCalls)
	fmt.Printf("%-14s %d 方法 %d 字段  LCOM4=%d\n", c.name, len(c.methods), len(c.fields), len(comps))
	for i, g := range comps {
		fmt.Printf("  分量%d（%d 个方法）: %v\n", i+1, len(g), g)
	}
	if len(comps) >= 2 {
		fmt.Printf("  → 一个类在做 %d 件事，按分量拆\n", len(comps))
	} else {
		fmt.Printf("  → 单职责\n")
	}
}

func main() {
	// 案例 A：记账类。balance/frozen 一组，lastSeen 一组，应为 2。
	account := class{
		name:   "Account",
		fields: []string{"balance", "frozen", "lastSeen"},
		methods: []method{
			{"Deposit", []string{"balance"}, nil},
			{"Withdraw", []string{"balance", "frozen"}, nil},
			{"Freeze", []string{"frozen"}, nil},
			{"Touch", []string{"lastSeen"}, nil},
			{"IsDormant", []string{"lastSeen"}, nil},
		},
	}

	// 案例 B：订单服务。Pay 内部调用 checkLimit，把 limit 那一簇拽进主分量。
	order := class{
		name:   "OrderService",
		fields: []string{"amount", "status", "audit", "limit"},
		methods: []method{
			{"Pay", []string{"amount", "status"}, []string{"checkLimit"}},
			{"Refund", []string{"amount", "status"}, nil},
			{"Close", []string{"status"}, nil},
			{"Describe", []string{"status"}, nil},
			{"checkLimit", []string{"limit"}, nil},
			{"ExportAudit", []string{"audit"}, nil}, // 由运维脚本调用，同类里没人调它
		},
	}

	// 案例 C：高内聚对照。三个方法都围着同两个字段转。
	retry := class{
		name:   "RetryPolicy",
		fields: []string{"max", "backoff"},
		methods: []method{
			{"Allow", []string{"max"}, nil},
			{"Delay", []string{"backoff"}, nil},
			{"Step", []string{"max", "backoff"}, []string{"Delay"}},
		},
	}

	for _, c := range []class{account, order, retry} {
		report(c, true)
		if c.name == "OrderService" {
			fmt.Printf("  （关掉方法调用边再算一次：LCOM4=%d，差 1 就是 checkLimit 被调用边焊住的结果）\n",
				len(lcom4(c, false)))
		}
		fmt.Println()
	}
}
