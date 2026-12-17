package main

import (
	"fmt"
	"math"
)

// rolloutShares：滚动发布里逐个替换副本时，新版本承接流量的占比（整数百分数）。
func rolloutShares(total int) []int {
	out := make([]int, 0, total)
	for replaced := 1; replaced <= total; replaced++ {
		out = append(out, replaced*100/total)
	}
	return out
}

// combinations：n 个布尔开关最多有 2^n 种组合。
func combinations(n uint) uint64 {
	return 1 << n
}

// rollbackWindow：回滚窗口由制品、配置、数据三条线里最早关闭的那条决定。
func rollbackWindow(artifactDays, configDays, contractDays int) int {
	w := artifactDays
	if configDays < w {
		w = configDays
	}
	if contractDays < w {
		w = contractDays
	}
	return w
}

// oldCodeRuns：六次发布里，上一版代码在第 step 步（0 起）之后还能不能跑。
// 0 expand、1 双写、2 回填、3 切读、4 停旧写、5 contract（删旧列）。
func oldCodeRuns(step int) bool {
	return step < 5
}

// classifyChange：按变更分类返回级别和默认退出码。
func classifyChange(kind string) (string, int) {
	switch kind {
	case "add-optional", "deprecate":
		return "SAFE", 0
	case "add-enum", "change-default":
		return "WARN", 0
	default:
		return "BREAKING", 1
	}
}

// propagate：n 跳链路，每跳转发成功率 p，全链保持染色的概率是 p^n。
func propagate(p float64, hops int) float64 {
	return math.Pow(p, float64(hops))
}

// graceNeedTenths：宽限期 ≥ (D + drain) × 1.3，单位 0.1 秒，用整数避免浮点误差。
func graceNeedTenths(d, drain int) int {
	return (d + drain) * 13
}

// validStartOrder：启动七步必须按固定顺序；只要有一对相邻步骤颠倒就不合法。
func validStartOrder(steps []string) bool {
	rank := map[string]int{"版本": 0, "日志": 1, "配置": 2, "校验": 3, "转运行期配置": 4, "装配组件": 5, "运行": 6}
	for i := 1; i < len(steps); i++ {
		if rank[steps[i]] < rank[steps[i-1]] {
			return false
		}
	}
	return true
}

func main() {
	// [1] 发布策略：4 个副本逐台滚动，新版本流量占比每步变化。
	shares := rolloutShares(4)
	fmt.Printf("[1] 发布策略：4 副本逐台滚动 → 新版本流量 %d%%→%d%%→%d%%→%d%%，共存 %d 步；金丝雀 5%% 封顶\n",
		shares[0], shares[1], shares[2], shares[3], len(shares)-1)

	// [2] 特性开关：开关越多，组合数按 2^n 翻倍。
	fmt.Printf("[2] 特性开关：10 个开关 → %d 种组合；20 个 → %d 种（不是多一条分支）\n",
		combinations(10), combinations(20))

	// [3] 回滚设计：窗口取三条线最早关闭的那条；5 < 30 判 NO-GO。
	w := rollbackWindow(5, 30, 30)
	verdict := "GO"
	if w < 30 {
		verdict = "NO-GO"
	}
	fmt.Printf("[3] 回滚：窗口=min(制品5, 配置30, 数据30)=%d 天；要求 30 天 → %d < 30，%s\n", w, w, verdict)

	// [4] 数据库变更：六次发布前五步旧代码都能跑，contract 之后不能。
	oldAfterExpand := oldCodeRuns(0)
	oldAfterContract := oldCodeRuns(5)
	fmt.Printf("[4] 数据库变更：6 次发布；expand 后旧代码可跑=%t，contract 删旧列后=%t（唯一不可逆）\n",
		oldAfterExpand, oldAfterContract)

	// [5] 向后兼容：四项改动分类统计，有 BREAKING 就退出 1。
	changes := []string{"add-optional", "add-enum", "drop-field", "change-response-type"}
	safe, warn, breaking := 0, 0, 0
	for _, c := range changes {
		level, code := classifyChange(c)
		switch {
		case code == 1:
			breaking++
		case level == "WARN":
			warn++
		default:
			safe++
		}
	}
	fmt.Printf("[5] 向后兼容：4 项变更 → SAFE=%d WARN=%d BREAKING=%d；有 BREAKING → exit1\n", safe, warn, breaking)

	// [6] 灰度与染色：每跳 99% 透传，10 跳 / 30 跳各剩多少。
	p10 := propagate(0.99, 10) * 100
	p30 := propagate(0.99, 30) * 100
	fmt.Printf("[6] 灰度与染色：每跳 99%% × 10 跳 → %.1f%%；× 30 跳 → %.1f%%；一跳漏传 → 0.0%%（全链路混部）\n", p10, p30)

	// [7] 优雅停机：D=3s、drain=1s，宽限期按 (D+drain)×1.3 算。
	need := graceNeedTenths(3, 1)
	pass := 60 >= need
	short := 40 >= need
	fmt.Printf("[7] 优雅停机：D=3s + drain=1s → grace ≥ %.1fs；设 6s 通过=%t，设 4s 通过=%t\n",
		float64(need)/10, pass, short)

	// [8] 应用框架：标准七步顺序合法，先装配后读配置非法。
	good := []string{"版本", "日志", "配置", "校验", "转运行期配置", "装配组件", "运行"}
	bad := []string{"版本", "日志", "装配组件", "配置", "校验", "转运行期配置", "运行"}
	fmt.Printf("[8] 应用框架：启动 7 步 + 退出 3 步；标准顺序合法=%t，先装配后读配置合法=%t\n",
		validStartOrder(good), validStartOrder(bad))
}