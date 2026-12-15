// 13.3 原理版：默认拒绝 + 白名单的可达性。从 internet 出发，只沿白名单里的边走。
package main

import (
	"fmt"
	"sort"
)

type edge struct{ from, to string }

// 六节点拓扑：internet → waf → web → app → db，另有 internet → admin → db 这条绕过边
var edges = []edge{{"internet", "waf"}, {"waf", "web"}, {"web", "app"}, {"app", "db"},
	{"internet", "admin"}, {"admin", "db"}}

// 收敛策略：只放行业务链路上的四条边，internet → admin 不在白名单里
var minAllow = map[edge]bool{
	{"internet", "waf"}: true, {"waf", "web"}: true,
	{"web", "app"}: true, {"app", "db"}: true,
}

// reachable：广度优先走允许边，返回到达的目标（不含起点 internet）
func reachable(allow map[edge]bool) []string {
	seen, queue := map[string]bool{}, []string{"internet"}
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		for _, e := range edges {
			if e.from == n && allow[e] && !seen[e.to] && e.to != "internet" {
				seen[e.to], queue = true, append(queue, e.to)
			}
		}
	}
	out := make([]string, 0, len(seen))
	for n := range seen {
		out = append(out, n)
	}
	sort.Strings(out) // 固定顺序，两端输出逐字一致
	return out
}

func main() {
	all := map[edge]bool{}
	for _, e := range edges {
		all[e] = true
	}
	full, tight := reachable(all), reachable(minAllow)
	fmt.Println("== 可达性（六节点拓扑，起点 internet）==")
	fmt.Printf("全通：可达目标 %d %v（连起点共 %d 节点，走过 %d 条边）\n", len(full), full, len(full)+1, len(edges))
	fmt.Printf("收敛：可达目标 %d %v（连起点共 %d 节点，放行 %d 条边）\n", len(tight), tight, len(tight)+1, len(minAllow))
	fmt.Printf("关键边 internet->admin->db：全通 %t / 收敛 %t\n", has(full, "admin"), has(tight, "admin"))
}

func has(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}
