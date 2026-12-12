package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/casbin/casbin/v2"
)

type subject struct {
	Name   string
	Dept   string // 必须由服务端属性源填充，不能取自请求体
	Amount int
	Source string // 仅用于演示属性来源
}

func check(e *casbin.Enforcer, s subject) {
	ok, err := e.Enforce(s, "order", "read")
	if err != nil {
		ok = false // 求值出错必须按拒绝处理，不能只看 bool 的零值
	}
	fmt.Printf("name=%-8s dept=%-8s amount=%-6d source=%-7s allow=%-5v err=%v\n",
		s.Name, s.Dept, s.Amount, s.Source, ok, err)
}

func fallback() {
	role := map[string]string{"lin": "finance", "guest": "none"}
	perms := map[string]bool{"finance": true}
	fmt.Println("AUTHZ_ABAC=off：回退静态 RBAC，判定只查角色表")
	for _, name := range []string{"lin", "guest"} {
		fmt.Printf("name=%-8s role=%-8s allow=%v\n", name, role[name], perms[role[name]])
	}
}

func main() {
	if strings.EqualFold(os.Getenv("AUTHZ_ABAC"), "off") {
		fallback()
		return
	}

	e, err := casbin.NewEnforcer("model.conf", "policy.csv")
	if err != nil {
		panic(err)
	}
	fmt.Println("== 正常策略：model.conf + policy.csv ==")
	check(e, subject{Name: "lin", Dept: "tech", Amount: 8000, Source: "server"})
	check(e, subject{Name: "lin", Dept: "tech", Amount: 12000, Source: "server"})
	// 下面这行故意演示：属性取自请求体时，策略无法分辨真假。
	check(e, subject{Name: "mallory", Dept: "tech", Amount: 100, Source: "client"})

	// 模拟策略没加载：清空内存策略，验证 PDP 的默认拒绝。
	denyAll, err := casbin.NewEnforcer("model.conf", "policy.csv")
	if err != nil {
		panic(err)
	}
	policies, _ := denyAll.GetPolicy()
	denyAll.RemovePolicies(policies)
	fmt.Println("== 失败路径：策略未加载（内存策略为空） ==")
	check(denyAll, subject{Name: "lin", Dept: "tech", Amount: 8000, Source: "server"})
}
