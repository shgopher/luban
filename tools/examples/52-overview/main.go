// 52 章概论的六把尺子：只用标准库、固定输入，输出可逐字复跑。
// 跑法：go run main.go
package main

import (
	"fmt"
	"math"
)

func max(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func gate(cov, threshold float64, reported bool) (string, int) {
	if !reported {
		return "MISS", 1
	}
	if cov >= threshold {
		return "PASS", 0
	}
	return "FAIL", 1
}

func main() {
	// [1] 复用：52.1 的六步模型，命中率只作用于 deps 与 compile。
	checkout, deps, compile, unit, integration, pack := 0.5, 3.0, 4.0, 6.0, 5.0, 1.0
	cold := checkout + deps + compile + unit + integration + pack
	shard := unit/4 + 0.3 // 4 片并行，汇总固定 0.3 分钟
	path := func(hit float64) float64 {
		return checkout + deps*(1-hit) + compile*(1-hit) + max(shard, integration) + pack
	}
	full, h90 := path(1), path(0.9)

	// [2] 分层：52.2 的真实量级；gofmt 5 ms，vet 280 ms，staticcheck 4.0 s。
	costFactor := 4000.0 / 5.0

	// [3] 降噪：52.3 同一依赖的两种入口。
	moduleAlerts, reachable := 17, 0
	exitSafe, exitReach := 0, 3

	// [4] 排队与抖动：52.4 的解析模型。
	lambda, runners := 25.0, 8.0
	expected := 1.5 + 0.85*4 + 0.85*0.9*(6+10)
	rho := lambda * expected / 60 / runners
	flake := 1 - math.Pow(1-0.001, 500)

	// [5] 门禁：52.5 真实覆盖率 35.7，门槛变了，代码没变。
	cov := 35.7
	strict, strictCode := gate(cov, 50, true)
	relaxed, relaxedCode := gate(cov, 30, true)
	missed, missedCode := gate(cov, 50, false)

	// [6] 复现：52.6 的 -check 三步。
	entries, files := 10, 2
	checkOK, drift, regenOK := 0, 1, 0

	fmt.Printf("[1] 复用：%.1f 分钟 → %.1f 分钟；命中 90%% 时 %.1f 分钟\n", cold, full, h90)
	fmt.Printf("[2] 分层：L0 5ms → L2 4000ms（%.0f 倍）；vet 0 条，staticcheck 2 条\n", costFactor)
	fmt.Printf("[3] 降噪：%d 条模块告警 → %d 条可达；exit %d vs %d\n", moduleAlerts, reachable, exitSafe, exitReach)
	fmt.Printf("[4] 排队：λ=%.0f/h，%d 台，理论 ρ=%.2f；500 测试 flake 0.1%% → %.1f%% 随机红\n", lambda, int(runners), rho, flake*100)
	fmt.Printf("[5] 门禁：cov=%.1f，门槛50→%s(exit%d)，门槛30→%s(exit%d)，漏报→%s(exit%d)\n", cov, strict, strictCode, relaxed, relaxedCode, missed, missedCode)
	fmt.Printf("[6] 复现：%d 条规范生成 %d 个文件；-check %d / 手改 %d / 重生成 %d\n", entries, files, checkOK, drift, regenOK)
}
