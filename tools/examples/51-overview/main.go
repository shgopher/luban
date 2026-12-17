package main

import "fmt"

func main() {
	// [1] 等待（51.1）：冲突数随分叉宽度涨，封顶于分支碰过的文件数
	conflicts := map[int]int{1: 0, 2: 1, 3: 1, 5: 2, 10: 2, 20: 6}
	rework := func(ages []int) float64 {
		total := 0.0
		for _, age := range ages {
			total += float64(conflicts[age])*15 + 5
		}
		return total / float64(len(ages))
	}
	short := []int{1, 1, 1, 1, 2, 1, 1, 2, 1, 1, 1, 2}
	long := []int{1, 2, 5, 10, 10, 10, 20, 5, 3, 10, 2, 20}
	const prsPerMonth = 12 * 2 * 21
	ps, pl := rework(short), rework(long)
	fmt.Printf("[1] 等待：短分支 %.0f min/PR → %.0f h/月，长分支 %.0f min/PR → %.0f h/月，差 %.0f 人时\n",
		ps, ps*prsPerMonth/60, pl, pl*prsPerMonth/60, (pl-ps)*prsPerMonth/60)

	// [2] 拦截（51.2）：M/M/1 队列，等待按 ρ/(1-ρ) 放大
	queue := func(lambda, size, cap float64) (rho, wait float64) {
		mu := cap / size
		rho = lambda / mu
		service := 60 / mu
		wait = rho / (1 - rho) * service
		return
	}
	rho1, wait1 := queue(1.28, 250, 400)
	rho2, wait2 := queue(1.28, 125, 400)
	fmt.Printf("[2] 拦截：ρ=%.2f 排队 %.1f 分钟 → 拆小后 ρ=%.2f 排队 %.1f 分钟（%.0f 倍）\n",
		rho1, wait1, rho2, wait2, wait1/wait2)

	// [3] 承诺（51.3）：有破坏就 major，否则有 feat 就 minor，否则有 fix 就 patch
	breaking, feat, fix := 1, 3, 2
	next := "v1.4.3"
	if breaking > 0 {
		next = "v2.0.0"
	} else if feat > 0 {
		next = "v1.5.0"
	} else if fix > 0 {
		next = "v1.4.3"
	}

	// [4] 边界（51.4）：一次典型改动的跨仓数
	// [5] 复现（51.5）：MVS 取所有声明里的最高版本
	// [6] 证据（51.6）：范围 → 在途 → 证据 → 类型，四个出口
	fmt.Println("[3] 承诺：7 条提交 breaking=1 feat=3 fix=2 → 下一个版本", next)
	fmt.Println("[4] 边界：跨仓数=3 → 单仓 1 PR + 1 CI + 1 锁文件；多仓 3 PR + 3 CI + 3 锁文件 + 1 次对齐")
	fmt.Println("[5] 复现：a 要 c@1.3.0、b 要 c@1.4.0 → c v1.4.0；b 升 v1.2.0 后连带 c v1.5.0")
	findings := []struct {
		id, scope, conf, evid string
		inDiff                bool
	}{
		{"F1", "blocker", "high", "measured", true},
		{"F2", "blocker", "low", "unverified", true},
		{"F3", "followup", "high", "inferred", true},
		{"F4", "escalate", "high", "measured", true},
		{"F5", "blocker", "high", "measured", false},
	}
	counts := map[string]int{}
	for _, f := range findings {
		var verdict string
		switch {
		case f.scope == "escalate":
			verdict = "停上报"
		case !f.inDiff:
			verdict = "拒绝(范围外)"
		case f.conf == "low" && f.evid == "unverified":
			verdict = "拒绝(噪音)"
		case f.scope == "followup":
			verdict = "跟进"
		case f.scope == "blocker" && f.evid == "measured":
			verdict = "BLOCKER"
		default:
			verdict = "建议"
		}
		counts[verdict]++
	}
	fmt.Printf("[6] 证据：5 条意见 → BLOCKER=%d 跟进=%d 停上报=%d 拒绝=%d\n",
		counts["BLOCKER"], counts["跟进"], counts["停上报"],
		counts["拒绝(噪音)"]+counts["拒绝(范围外)"])
}
