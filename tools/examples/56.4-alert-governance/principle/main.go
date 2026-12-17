// 告警治理原理版：30 行核心逻辑，把一套告警的"噪声账"算出来。
// 运行：go run main.go（只依赖标准库）；有任一准入红线不达标时退出码为 1。
package main

import (
	"fmt"
	"os"
	"sort"
)

type alert struct {
	name       string
	sev        string
	owner      string // 空串 = 没人认领
	runbook    bool   // 有没有"响了照着做"的处置手册
	firesWeek  int    // 每周触发次数
	actionable int    // 触发后确实需要人动作的百分比
	staleDays  int    // 距离上次评审过了多少天
}

// noise 返回这条告警一周里"响了但不需要动作"的次数。
func (a alert) noise() float64 {
	return float64(a.firesWeek) * float64(100-a.actionable) / 100
}

func main() {
	alerts := []alert{
		{"checkout-error-budget", "P1", "order", true, 12, 90, 10},
		{"cart-5xx", "P1", "cart", true, 30, 60, 45},
		{"node-cpu-high", "P2", "", true, 200, 5, 200},
		{"disk-90", "P3", "infra", true, 8, 50, 30},
		{"cert-expiry", "P2", "infra", false, 2, 100, 120},
		{"mq-lag", "P2", "order", true, 50, 30, 60},
		{"login-fail-rate", "P1", "auth", true, 6, 80, 5},
		{"old-service-restart", "P3", "", true, 40, 10, 400},
	}

	fires, noise := 0, 0.0
	noOwner, noRunbook, critNoRB, stale := 0, 0, 0, 0
	for _, a := range alerts {
		fires += a.firesWeek
		noise += a.noise()
		if a.owner == "" {
			noOwner++
		}
		if !a.runbook {
			noRunbook++
			if a.sev == "P0" || a.sev == "P1" {
				critNoRB++
			}
		}
		if a.staleDays > 180 {
			stale++
		}
	}

	sort.Slice(alerts, func(i, j int) bool { return alerts[i].noise() > alerts[j].noise() })
	fmt.Println("== 告警存量审计：按每周噪声从大到小 ==")
	for _, a := range alerts {
		owner := a.owner
		if owner == "" {
			owner = "<空>"
		}
		mark := ""
		if a.staleDays > 180 {
			mark = "  <- 过期未评审"
		}
		fmt.Printf("%-24s %-2s fires=%-3d actionable=%-3d%% noise=%6.1f stale=%-3d天 owner=%-5s runbook=%v%s\n",
			a.name, a.sev, a.firesWeek, a.actionable, a.noise(), a.staleDays, owner, a.runbook, mark)
	}

	ratio := noise / float64(fires) * 100
	stalePct := float64(stale) / float64(len(alerts)) * 100
	fmt.Println("== 记分卡 ==")
	fmt.Printf("fires=%d noise=%.1f noise_ratio=%.1f%% missing_owner=%d missing_runbook=%d critical_missing_runbook=%d stale=%d(%.0f%%)\n",
		fires, noise, ratio, noOwner, noRunbook, critNoRB, stale, stalePct)

	gates := []struct {
		name string
		pass bool
	}{
		{"噪声比 <= 30%", ratio <= 30},
		{"P0/P1 无缺 runbook", critNoRB == 0},
		{"无 owner 的告警 = 0", noOwner == 0},
		{"过期未评审 <= 20%", stalePct <= 20},
	}
	fail := 0
	for _, g := range gates {
		if g.pass {
			fmt.Println("PASS", g.name)
		} else {
			fmt.Println("FAIL", g.name)
			fail++
		}
	}
	if fail > 0 {
		os.Exit(1)
	}
}