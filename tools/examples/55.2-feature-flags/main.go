package main

import (
	"fmt"
	"hash/fnv"
	"sort"
)

// flag 是一个特性开关。这几个字段各有作用，缺一个就会留下隐患：
// enabled 是 kill switch（总闸），rollout 是放量比例，defaultValue 是"求值不出来时"的兜底。
type flag struct {
	key          string
	enabled      bool
	rollout      int    // 0–100
	salt         string // 分桶盐，上线后不能改
	defaultValue bool
	owner        string
	expires      string // 计划移除日期
}

func bucket(user, salt string) int {
	h := fnv.New32a()
	h.Write([]byte(salt + ":" + user))
	return int(h.Sum32() % 100)
}

// eval 返回 (值, 来源)。来源必须能解释：kill switch / override / rollout / default / error。
func eval(f flag, user string, override *bool, providerDown bool) (bool, string) {
	if override != nil {
		return *override, "override"
	}
	if providerDown {
		return f.defaultValue, "default(provider-down)"
	}
	if !f.enabled {
		return false, "kill-switch"
	}
	if bucket(user, f.salt) < f.rollout {
		return true, "rollout"
	}
	return false, "rollout"
}

func main() {
	flags := []flag{
		{"checkout.v2", true, 20, "checkout-v2-2026", false, "team-order", "2027-01-31"},
		{"new-search", true, 50, "search-2026-10", false, "team-search", "2026-09-30"}, // 已过期
		{"dark-mode", false, 100, "dark-2026", false, "team-web", "2026-09-01"},        // 已过期且关闭
		{"risk-strict", true, 100, "risk-2026", true, "team-risk", "2026-12-31"},
	}
	users := []string{"u-1", "u-2", "u-3", "u-4", "u-5", "u-6"}

	fmt.Println("① 正常求值（checkout.v2，rollout=20%）")
	fmt.Printf("%-6s %-6s %-6s %s\n", "USER", "BUCKET", "VALUE", "SOURCE")
	on := 0
	for _, u := range users {
		v, src := eval(flags[0], u, nil, false)
		if v {
			on++
		}
		fmt.Printf("%-6s %-6d %-6v %s\n", u, bucket(u, flags[0].salt), v, src)
	}
	fmt.Printf("抽样命中 %d/%d（分桶是确定的：同一 user 永远同一结果）\n", on, len(users))
	bigOn := 0
	for i := 0; i < 200; i++ {
		if v, _ := eval(flags[0], fmt.Sprintf("u-%d", i), nil, false); v {
			bigOn++
		}
	}
	fmt.Printf("200 个用户：%d/200 = %.1f%%（比例要够大样本才看得出来）\n\n", bigOn, float64(bigOn)/2)

	fmt.Println("② 出问题：kill switch 打开（不需要发版、不需要回滚部署）")
	f := flags[0]
	f.enabled = false
	for _, u := range users[:2] {
		v, src := eval(f, u, nil, false)
		fmt.Printf("   %-4s value=%-6v source=%s\n", u, v, src)
	}

	fmt.Println("\n③ 开关服务不可用：回落默认值，且默认值必须是安全值")
	for _, u := range users[:2] {
		v, src := eval(flags[0], u, nil, true)
		fmt.Printf("   %-4s value=%-6v source=%s\n", u, v, src)
	}

	fmt.Println("\n④ 白名单覆盖：内部账号强制打开，不受 rollout 影响")
	yes := true
	v, src := eval(flags[0], "u-1", &yes, false)
	fmt.Printf("   u-1 value=%v source=%s\n", v, src)

	fmt.Println("\n⑤ 开关债：过期未清理的开关")
	stale := 0
	sort.Slice(flags, func(i, j int) bool { return flags[i].expires < flags[j].expires })
	for _, f := range flags {
		mark := ""
		if f.expires < "2026-10-29" {
			mark = "  ← 已过期，应删除"
			stale++
		}
		fmt.Printf("   %-14s owner=%-12s expires=%s%s\n", f.key, f.owner, f.expires, mark)
	}
	fmt.Printf("   过期 %d/%d（每个过期开关都是一条没人维护的分支）\n", stale, len(flags))
}
