// 原理版：治理平台的四个动作——鉴权、按服务授权、审计、回滚。
// 纯标准库，go run main.go 即可跑；不依赖注册中心或配置中心。
package main

import "fmt"

type user struct {
	role     string
	services map[string]bool // operator 负责的服务集合；admin 忽略此字段
}

var roles = map[string]int{"viewer": 0, "operator": 1, "admin": 2}

type change struct {
	who, svc, field string
	from, to        int
}

func main() {
	users := map[string]user{
		"alice": {"operator", map[string]bool{"user-svc": true}},
		"bob":   {"operator", map[string]bool{"order-svc": true}},
		"carol": {"admin", map[string]bool{}},
	}
	state := map[string]map[string]int{
		"user-svc":  {"limit": 1000},
		"order-svc": {"limit": 800},
	}
	var audit []change

	apply := func(who, svc, field string, to int) string {
		u, ok := users[who]
		if !ok {
			return fmt.Sprintf("拒绝：用户 %s 不存在", who)
		}
		if roles[u.role] < roles["operator"] {
			return fmt.Sprintf("拒绝：%s 只有浏览权限", who)
		}
		if u.role != "admin" && !u.services[svc] {
			return fmt.Sprintf("拒绝：%s 不负责 %s（负责人才能改）", who, svc)
		}
		from := state[svc][field]
		state[svc][field] = to
		audit = append(audit, change{who, svc, field, from, to})
		return fmt.Sprintf("成功：%s 把 %s.%s 从 %d 改为 %d", who, svc, field, from, to)
	}

	fmt.Println(apply("alice", "user-svc", "limit", 500))
	fmt.Println(apply("alice", "order-svc", "limit", 3000))
	fmt.Println(apply("bob", "order-svc", "limit", 2000))
	fmt.Println(apply("carol", "order-svc", "limit", 3000))

	fmt.Println("\n审计流水（谁 / 服务 / 字段 / 旧值 → 新值）：")
	for _, c := range audit {
		fmt.Printf("  %-5s %-10s %-5s %4d → %4d\n", c.who, c.svc, c.field, c.from, c.to)
	}

	last := audit[len(audit)-1]
	state[last.svc][last.field] = last.from // 回滚只认审计里的旧值
	fmt.Printf("\n回滚最后一条：%s.%s 恢复为 %d\n", last.svc, last.field, last.from)
	fmt.Printf("服务 SDK 直接读配置中心副本：order-svc.limit = %d（不经过平台）\n", state["order-svc"]["limit"])
}
