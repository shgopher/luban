package main

import (
	"fmt"
	"sort"
	"strings"
)

// 用 -1 表示「没写」；CPU 单位 m（毫核），内存单位 Mi。
type spec struct {
	name                           string
	cpuReq, cpuLim, memReq, memLim int
}

func qos(s spec) string {
	if s.cpuReq < 0 && s.cpuLim < 0 && s.memReq < 0 && s.memLim < 0 {
		return "BestEffort"
	}
	req := [2]int{s.cpuReq, s.memReq}
	lim := [2]int{s.cpuLim, s.memLim}
	// 只写 limits 时，Kubernetes 把 requests 补成与 limits 相同。
	if req[0] < 0 {
		req[0] = lim[0]
	}
	if req[1] < 0 {
		req[1] = lim[1]
	}
	if lim[0] >= 0 && lim[1] >= 0 && req[0] == lim[0] && req[1] == lim[1] {
		return "Guaranteed"
	}
	return "Burstable"
}

func main() {
	// 账1：四个组合如何落到三档 QoS。
	cases := []spec{
		{"none", -1, -1, -1, -1},
		{"req-only", 100, -1, 64, -1},
		{"lim-only", -1, 200, -1, 128},
		{"equal", 100, 100, 64, 64},
		{"half-auto", -1, 100, 50, 100},
	}
	fmt.Println("账1 QOS")
	for _, c := range cases {
		fmt.Printf("  %-13s → %s\n", c.name, qos(c))
	}

	// 账2：YAML 里的两个数字换成 cgroup 文件值（cgroup v1 口径）。
	shares := 250 * 1024 / 1000
	quota := 500 * 100000 / 1000
	mi, decimalM := 128*1024*1024, 128*1000*1000
	fmt.Printf("账2 CGROUP requests.cpu=250m → cpu.shares=%d; 不写 → cpu.shares=1024\n", shares)
	fmt.Printf("账2 CGROUP limits.cpu=500m → cfs_quota_us=%d, cfs_period_us=100000\n", quota)
	fmt.Printf("账2 CGROUP limits.memory=128Mi=%d vs 128M=%d, 差=%.2f%%\n", mi, decimalM, float64(mi-decimalM)*100/float64(decimalM))

	// 账3：内存压力时先按 QoS、再按超出 request 的比例排序。
	type victim struct {
		name, class string
		over        float64
	}
	rank := map[string]int{"BestEffort": 0, "Burstable": 1, "Guaranteed": 2}
	vs := []victim{{"batch", "BestEffort", 9}, {"api", "Burstable", 3}, {"cache", "Burstable", 1.5}, {"pay", "Guaranteed", 0}}
	sort.Slice(vs, func(i, j int) bool {
		if rank[vs[i].class] != rank[vs[j].class] {
			return rank[vs[i].class] < rank[vs[j].class]
		}
		return vs[i].over > vs[j].over
	})
	order := make([]string, 0, len(vs))
	for _, v := range vs {
		order = append(order, fmt.Sprintf("%s(%s,超%.1f倍)", v.name, v.class, v.over))
	}
	fmt.Printf("账3 EVICT %s\n", strings.Join(order, " → "))

	// 账4：CFS 每 100ms 结算一次，跑满 50m 时 30ms 的活要跨 6 个周期。
	for _, m := range []int{50, 100} {
		budget := m * 100 / 1000 // 每周期可用毫秒
		periods := (30 + budget - 1) / budget
		fmt.Printf("账4 THROTTLE cpu=%dm 预算=%dms/100ms 30ms 的活→%d 周期(%dms)\n", m, budget, periods, periods*100)
	}

	// 账5：LimitRange 补默认值后，Pod 从 BestEffort 变 Burstable；ResourceQuota 按 requests 累加。
	used := 200 + 700
	fmt.Println("账5 ADMIT LimitRange defaultRequest=200m → 未声明 Pod 的 requests.cpu=200m，QoS=Burstable")
	fmt.Printf("账5 QUOTA used=%dm + new=200m → %dm > 1000m，拒绝\n", used, used+200)
}
