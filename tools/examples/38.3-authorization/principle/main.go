package main

import "fmt"

type subject struct {
	name   string
	dept   string
	amount int
}

func abacAllow(s subject) bool { return s.dept == "tech" && s.amount < 10000 }

func reachable(from, to string, edges map[string][]string) bool {
	queue := []string{from}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur == to {
			return true
		}
		queue = append(queue, edges[cur]...)
	}
	return false
}

func main() {
	// RBAC：先查人有什么角色，再查角色有什么权限。
	roles := map[string]string{"lin": "finance"}
	perms := map[string]map[string]bool{"finance": {"order:read": true}}
	fmt.Println("RBAC lin/order:read =", perms[roles["lin"]]["order:read"])

	// 角色数按维度相乘：10 资源 × 5 操作 × 3 范围 × 3 租户 × 4 项目角色。
	dims := []int{10, 5, 3, 3, 4}
	n := 1
	for _, d := range dims {
		n *= d
	}
	fmt.Printf("RBAC 角色数 = %d，新增一类资源要补 %d 个角色\n", n, n/dims[0])

	// ABAC：部门与金额都从服务端属性来，策略现场算。
	lin := subject{"lin", "tech", 8000}
	clientClaim := subject{"mallory", "tech", 100} // 模拟请求体自报属性
	fmt.Println("ABAC lin(tech,8000) =", abacAllow(lin))
	fmt.Println("ABAC mallory(自称tech,100) =", abacAllow(clientClaim), "<- 属性可伪造")

	// ReBAC：沿关系边找路径；撤销关系就是删边。
	edges := map[string][]string{"lin": {"team-a"}, "team-a": {"folder-7"}}
	fmt.Println("ReBAC lin→folder-7 =", reachable("lin", "folder-7", edges))
	delete(edges, "team-a")
	fmt.Println("ReBAC 撤销 team-a 后 =", reachable("lin", "folder-7", edges))
}
