// L1 分布式技术全景 · 纲领：五笔整数账。
//
// 只读标准库；不联网、不取系统时间、不用随机数。同一份源码在本机 Go 1.27.1
// 与远程 Go 1.24.5 上输出逐字一致。账里的数字都是算例假设，不是线上实测；
// 换成你的 QPS / 副本数，公式不变、数字会变。
package main

import "fmt"

// 账一：监控预算——早发现 T 分钟，少损失多少请求。
// 一次故障里，请求持续以 qps 打进来；发现晚了，多打的那段时间全是失败请求。
func accountMonitor() {
	const qps = 5000
	const mttdSlowMin = 60 // 没有链路时的发现时间（分钟）
	const mttdFastMin = 5  // 有指标+链路时的发现时间（分钟）
	slow := (mttdSlowMin - mttdFastMin) * 60 * qps
	fmt.Println("[账1] 监控预算：QPS", qps, "MTTD", mttdSlowMin, "min ->", mttdFastMin, "min")
	fmt.Println("      早发现", mttdSlowMin-mttdFastMin, "分钟 =", (mttdSlowMin-mttdFastMin)*60, "秒，少损失", slow, "个失败请求")
	fmt.Println("      公式：Δ请求 = Δ分钟 × 60 × QPS =", mttdSlowMin-mttdFastMin, "× 60 ×", qps, "=", slow)
}

// 账二：四格 × 五主线 = 20 个交叉点，逐个问「谁负责」。
// 1 表示这一格踩这条主线（有明确 owner），0 表示无人认领——就是查漏要找的洞。
func accountCross() {
	grid := []string{"监控", "资源", "数据", "流量"}
	lines := []string{"一致性", "可用性", "性能", "成本", "演进"}
	// 行=四格，列=五主线；刻意留两个 0 演示「查漏」。
	m := [4][5]int{
		{0, 1, 1, 1, 0}, // 监控：踩可用性/性能/成本，一致性与演进常漏
		{0, 1, 1, 1, 1},
		{1, 1, 1, 1, 0},
		{0, 1, 1, 1, 1},
	}
	fmt.Println("[账2] 交叉点账：4 格 × 5 主线 =", len(grid)*len(lines), "个交叉点")
	fmt.Print("      格子\\主线 ")
	for _, l := range lines {
		fmt.Print(l, " ")
	}
	fmt.Println()
	owned, holes := 0, 0
	for i, g := range grid {
		fmt.Print("      ", g, "        ")
		for _, v := range m[i] {
			fmt.Print(v, "  ")
			if v == 1 {
				owned++
			} else {
				holes++
			}
		}
		fmt.Println()
	}
	fmt.Println("      有 owner", owned, "个，无人认领", holes, "个——查漏就是把这个数降到 0")
}

// 账三：重试放大——每层最多重试 3 次，3 层串起来是多少。
func accountRetry() {
	const tries = 3
	const layers = 3
	total := 1
	for i := 0; i < layers; i++ {
		total *= tries
	}
	fmt.Println("[账3] 重试放大：每层最多", tries, "次尝试，", layers, "层串联")
	fmt.Println("      放大倍数 =", tries, "^", layers, "=", total, "倍（一次用户请求最坏打出", total, "次下游调用）")
}

// 账四：quorum——W+R>N 才保证读能看到最新写。
func accountQuorum() {
	const n = 3
	cfg := []struct {
		name string
		w, r int
	}{
		{"安全", 2, 2},
		{"省写", 1, 1},
		{"偏读", 1, 3},
	}
	fmt.Println("[账4] 副本账：N =", n, "判据 W + R > N")
	for _, c := range cfg {
		sum := c.w + c.r
		strong := "否（可能读旧值）"
		if sum > n {
			strong = "是"
		}
		fmt.Println("      ", c.name, "W =", c.w, "R =", c.r, "W+R =", sum, ">", n, "?", strong)
	}
}

// 账五：建系统顺序与排障顺序相反。
func accountOrder() {
	build := []string{"需求", "架构", "组件", "流量", "数据", "监控"}
	debug := []string{"监控", "流量", "资源", "数据"}
	fmt.Println("[账5] 建系统：", join(build))
	fmt.Println("      排障序：", join(debug), "——建系统最后做的监控，排障时第一个看")
}

func join(xs []string) string {
	s := ""
	for i, x := range xs {
		if i > 0 {
			s += " -> "
		}
		s += x
	}
	return s
}

func main() {
	fmt.Println("=== L1 分布式技术全景：五笔整数账（算例，非线上实测）===")
	fmt.Println()
	accountMonitor()
	fmt.Println()
	accountCross()
	fmt.Println()
	accountRetry()
	fmt.Println()
	accountQuorum()
	fmt.Println()
	accountOrder()
}
