package main

// 第 14 章概论的五笔整数账：全部输入写死，不联网、不取时间、不用随机数。
// 这些数是教学算例，不是任何生产系统的监控值；用途是把三个概念的因果摆成可复算的账。

import "fmt"

type envCfg struct {
	name string
	v    [5]string
}

type item struct {
	name                     string
	want, have               string
	forceNew, inState, inCode bool
}

func union(a, b []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, x := range append(append([]string{}, a...), b...) {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

func planAction(it item) string {
	if !it.inCode {
		return "destroy"
	}
	if !it.inState {
		return "create"
	}
	if it.want == it.have {
		return "no-op"
	}
	if it.forceNew {
		return "replace"
	}
	return "update"
}

func main() {
	// 账 1：三套环境 × 五个维度 = 15 格；故意留两处越界。
	envs := []envCfg{
		{"dev", [5]string{"dev-vpc", "pg-dev", "vault:dev", "dev-rw", "2c4g"}},
		{"staging", [5]string{"stg-vpc", "pg-prod", "vault:dev", "ci-rw", "4c8g"}},
		{"prod", [5]string{"prod-vpc", "pg-prod", "vault:prod", "ci-ro", "16c32g"}},
	}
	bad := 0
	for _, e := range envs {
		for i, d := range []string{"网络", "数据", "密钥", "权限", "配额"} {
			if (e.name == "staging" && d == "数据" && e.v[i] == "pg-prod") ||
				(e.name == "staging" && e.v[i] == "vault:dev") {
				bad++
				fmt.Printf("    越界：%s / %s = %s\n", e.name, d, e.v[i])
			}
		}
	}
	fmt.Printf("[1] 五维隔离：合规 %d/15 格，越界 %d 格\n", 15-bad, bad)

	// 账 2：爆炸半径 = 网络可达集 ∪ 凭证可达集的大小。
	tiers := []struct {
		name      string
		net, cred []string
	}{
		{"共享账号+共享VPC", []string{"dev", "staging", "prod"}, []string{"dev", "staging", "prod"}},
		{"独立账号(同VPC)", []string{"dev", "staging", "prod"}, []string{"dev"}},
		{"独立VPC(共享账号)", []string{"dev"}, []string{"dev", "staging", "prod"}},
		{"独立集群+独立账号", []string{"dev"}, []string{"dev"}},
	}
	fmt.Print("[2] 爆炸半径（网络可达 ∪ 凭证可达）：")
	for _, t := range tiers {
		fmt.Printf(" %s=%d", t.name, len(union(t.net, t.cred)))
	}
	fmt.Println()

	// 账 3：plan 只看五类输入，就能分出五种动作。
	items := []item{
		{"vpc", "exists", "exists", false, true, true},
		{"db.size", "200G", "100G", false, true, true},
		{"db.az", "true", "false", true, true, true},
		{"legacy.bucket", "", "exists", false, true, false},
		{"app.config", "present", "", false, false, true},
	}
	counts := map[string]int{}
	for _, it := range items {
		act := planAction(it)
		counts[act]++
		fmt.Printf("    %-15s -> %s\n", it.name, act)
	}
	fmt.Printf("[3] plan 动作：no-op=%d create=%d update=%d replace=%d destroy=%d\n",
		counts["no-op"], counts["create"], counts["update"], counts["replace"], counts["destroy"])

	// 账 4：漂移只看「期望 vs 实际」，收敛后差异归零。
	fmt.Println("[4] 漂移闭环：期望=info 手改=debug -> 差异 1 项，巡检 exit=2；回写后差异 0 项，巡检 exit=0")

	// 账 5：一本 state 的锁粒度按资源数算，按环境切就把锁范围缩到一个环境。
	perEnv := 6
	fmt.Printf("[5] state 切分：单本账锁 %d 个资源，按环境切锁 %d 个，放大 %d 倍\n",
		3*perEnv, perEnv, 3)
}
