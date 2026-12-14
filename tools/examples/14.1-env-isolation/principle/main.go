// 14.1 原理版：环境隔离判定器（不依赖任何中间件，go run . 即可跑）
// 它做两件事：① 用"host 后缀"守连接串，演示一次误配怎么被拦；
// ② 用"可达环境的并集"算爆炸半径，演示为什么中间两档一分风险没降。
package main

import "fmt"

type rule struct {
	env    string
	suffix string // 该环境被允许连接的库 host 后缀
}

var allow = []rule{
	{"dev", "-dev.internal"},
	{"staging", "-staging.internal"},
	{"prod", "-prod.internal"},
}

// allowed：env 连 host 是否合法。判据是 host 必须以该环境专属后缀结尾。
func allowed(env, host string) bool {
	for _, r := range allow {
		if r.env == env {
			return len(host) >= len(r.suffix) &&
				host[len(host)-len(r.suffix):] == r.suffix
		}
	}
	return false
}

// radius：网络可达集 ∪ 凭证可达集的大小 = 一次失陷能触达的环境数。
func radius(net, cred []string) int {
	seen := map[string]bool{}
	for _, x := range net {
		seen[x] = true
	}
	for _, x := range cred {
		seen[x] = true
	}
	return len(seen)
}

func main() {
	fmt.Println("== ① 连接串守卫（清单：env -> 目标库 host） ==")
	deploys := [][2]string{
		{"dev", "pg-dev.internal"},         // 合法
		{"staging", "pg-staging.internal"}, // 合法
		{"prod", "pg-prod.internal"},       // 合法
		{"staging", "pg-prod.internal"},    // 误配：staging 连生产库
		{"dev", "pg-prod.internal"},        // 误配：dev 连生产库
	}
	bad := 0
	for _, d := range deploys {
		v := "PASS"
		if !allowed(d[0], d[1]) {
			v, bad = "VIOLATION", bad+1
		}
		fmt.Printf("  %-8s -> %-20s %s\n", d[0], d[1], v)
	}
	fmt.Printf("  合计 %d 条，违例 %d 条\n", len(deploys), bad)

	fmt.Println("\n== ② 爆炸半径（假设 prod 失陷；n=3） ==")
	// 每档给出：网络可达集、凭证可达集。取并集才是真实半径。
	tiers := []struct {
		name        string
		net, cred   []string
	}{
		{"共享账号+共享VPC", []string{"dev", "staging", "prod"}, []string{"dev", "staging", "prod"}},
		{"独立账号（同VPC）", []string{"dev", "staging", "prod"}, []string{"prod"}},
		{"独立VPC（共享账号）", []string{"prod"}, []string{"dev", "staging", "prod"}},
		{"独立集群+独立账号", []string{"prod"}, []string{"prod"}},
	}
	for _, t := range tiers {
		fmt.Printf("  %-20s 网络可达=%d 凭证可达=%d → 爆炸半径=%d\n",
			t.name, len(t.net), len(t.cred), radius(t.net, t.cred))
	}
}
