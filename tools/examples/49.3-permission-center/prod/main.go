// 生产版：真实 casbin v2.107.0，策略文件由权限中心导出。
// 演示三件事：判定、热更新的真实行为、以及 effect / matcher 两个词能翻掉的安全语义。
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/casbin/casbin/v2"
)

func check(e *casbin.Enforcer, sub, dom, obj, act string) bool {
	ok, err := e.Enforce(sub, dom, obj, act)
	if err != nil {
		fmt.Printf("  enforce error: %v\n", err)
		return false
	}
	return ok
}

// check3 用于三层模型（sub, obj, act）：buggy 模型没有 dom
func check3(e *casbin.Enforcer, sub, obj, act string) bool {
	ok, err := e.Enforce(sub, obj, act)
	if err != nil {
		fmt.Printf("  enforce error: %v\n", err)
		return false
	}
	return ok
}

func main() {
	dir, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	modelPath := filepath.Join(dir, "model.conf")

	// ① 正常路径：模型是默认拒绝，策略里没写的一律 false
	e, err := casbin.NewEnforcer(modelPath, filepath.Join(dir, "policy.csv"))
	if err != nil {
		panic(err)
	}
	fmt.Println("== ① 四条判定（默认拒绝模型）")
	fmt.Println("sub      dom    obj      act    allowed")
	cases := []struct {
		sub, dom, obj, act string
	}{
		{"u-alice", "t-001", "order", "read"},
		{"u-alice", "t-001", "invoice", "read"},
		{"u-alice", "t-002", "order", "read"},
		{"u-bob", "t-001", "order", "refund"},
	}
	for _, c := range cases {
		fmt.Printf("%-8s %-6s %-8s %-6s %v\n", c.sub, c.dom, c.obj, c.act, check(e, c.sub, c.dom, c.obj, c.act))
	}

	// ② 失败路径 A：策略变了，进程没重载 —— 判定停在旧快照
	fmt.Println("\n== ② 失败路径 A：策略变更未重载 = 越权窗口")
	tmp := filepath.Join(os.TempDir(), "49.3-policy.csv")
	body, _ := os.ReadFile(filepath.Join(dir, "policy.csv"))
	if err := os.WriteFile(tmp, body, 0o644); err != nil {
		panic(err)
	}
	e2, err := casbin.NewEnforcer(modelPath, tmp)
	if err != nil {
		panic(err)
	}
	fmt.Printf("  改策略前：u-alice 读 invoice = %v\n", check(e2, "u-alice", "t-001", "invoice", "read"))
	f, _ := os.OpenFile(tmp, os.O_APPEND|os.O_WRONLY, 0o644)
	fmt.Fprintln(f, "p, manager, t-001, invoice, read") // 权限中心导出了新策略
	f.Close()
	fmt.Printf("  改策略后、未重载：%v（进程里还是旧快照）\n", check(e2, "u-alice", "t-001", "invoice", "read"))
	if err := e2.LoadPolicy(); err != nil {
		fmt.Printf("  LoadPolicy 失败：%v（此时必须保留旧策略并告警，不能清空）\n", err)
	}
	fmt.Printf("  LoadPolicy 之后：%v\n", check(e2, "u-alice", "t-001", "invoice", "read"))

	// ③ 失败路径 B：effect 写成 deny 优先，未列策略变成默认放行
	fmt.Println("\n== ③ 失败路径 B：deny 优先 effect = 未列策略默认放行")
	buggyModel := filepath.Join(os.TempDir(), "49.3-buggy.conf")
	buggyPolicy := filepath.Join(os.TempDir(), "49.3-buggy.csv")
	os.WriteFile(buggyModel, []byte(`[request_definition]
r = sub, obj, act
[policy_definition]
p = sub, obj, act, eft
[role_definition]
g = _, _
[policy_effect]
e = !some(where (p.eft == deny))
[matchers]
m = g(r.sub, p.sub) && r.obj == p.obj && r.act == p.act || r.sub == "root"
`), 0o644)
	os.WriteFile(buggyPolicy, []byte(`p, alice, /data, read, allow
p, admin, /data, write, allow
p, admin, /data, delete, deny
g, bob, admin
`), 0o644)
	b, err := casbin.NewEnforcer(buggyModel, buggyPolicy)
	if err != nil {
		panic(err)
	}
	fmt.Println("  请求                    allowed（原样 model：deny 优先 + root 全短路）")
	for _, c := range [][4]string{
		{"alice", "/data", "read", ""},
		{"bob", "/data", "write", ""},
		{"bob", "/data", "delete", ""},
		{"eve", "/data", "read", ""},
		{"eve", "/secret", "delete", ""},
		{"root", "/data", "write", ""},
		{"root", "/data", "delete", ""},
	} {
		fmt.Printf("  %-6s %-10s %-9s %v\n", c[0], c[1], c[2], check3(b, c[0], c[1], c[2]))
	}

	// 修 matcher：把 root 短路限定在 allow 行上，再跑一遍
	os.WriteFile(buggyModel, []byte(`[request_definition]
r = sub, obj, act
[policy_definition]
p = sub, obj, act, eft
[role_definition]
g = _, _
[policy_effect]
e = !some(where (p.eft == deny))
[matchers]
m = g(r.sub, p.sub) && r.obj == p.obj && r.act == p.act || r.sub == "root" && p.eft == "allow"
`), 0o644)
	fixed, err := casbin.NewEnforcer(buggyModel, buggyPolicy)
	if err != nil {
		panic(err)
	}
	fmt.Println("\n  同一个 model，只改 matcher 一处（root 只看 allow 行）：")
	for _, c := range [][3]string{
		{"root", "/data", "write"},
		{"root", "/data", "delete"},
		{"root", "/anything", "delete"},
		{"eve", "/secret", "delete"},
	} {
		fmt.Printf("  %-6s %-10s %-8s  %v\n", c[0], c[1], c[2], check3(fixed, c[0], c[1], c[2]))
	}
	fmt.Println("\n  注意：修完 matcher，eve 仍然放行 —— 默认放行是 effect 决定的，不是 matcher")
}
