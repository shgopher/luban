package main

import (
	"fmt"
	"math"
)

// gate：覆盖率门禁。reported=false 表示指标没上报，按失败处理。
func gate(cov, threshold float64, reported bool) (string, int) {
	if !reported {
		return "MISS", 1
	}
	if cov >= threshold {
		return "PASS", 0
	}
	return "FAIL", 1
}

// incremental：增量门禁，只看本次相对基线新增的失败。
func incremental(thisFailed, baseFailed bool) (string, int) {
	if thisFailed && !baseFailed {
		return "新失败/BLOCK", 1
	}
	if thisFailed && baseFailed {
		return "仍失败/放行", 0
	}
	if !thisFailed && baseFailed {
		return "已修复/放行", 0
	}
	return "通过", 0
}

func main() {
	// [1] 分层：数量 1000/100/10，单次耗时 0.01/1/60 秒（固定教学输入）。
	n := []float64{1000, 100, 10}
	cost := []float64{0.01, 1, 60}
	var pyramid, allE2E float64
	for i := range n {
		pyramid += n[i] * cost[i]
		allE2E += n[i] * 60
	}

	// [2] flaky：n 条里至少红一次的概率 = 1-(1-p)^n。
	p, count := 0.001, 500
	flaky := 1 - math.Pow(1-p, float64(count))
	flakyLow := 1 - math.Pow(1-0.0001, float64(count))

	// [3] 替身：重构多一次无害 Get，mock 红、fake 绿。
	mockGreen, fakeGreen := false, true

	// [4] 覆盖率：cov=35.7，门槛翻转；漏报按失败。
	cov := 35.7
	strict, strictCode := gate(cov, 50, true)
	relaxed, relaxedCode := gate(cov, 30, true)
	missed, missedCode := gate(cov, 50, false)

	// [5] 增量回归：本次/基线四类结果。
	pay, payCode := incremental(true, false)
	cart, cartCode := incremental(true, true)
	coupon, couponCode := incremental(false, true)

	// [6] 契约：can-i-deploy=false 不许上线。
	canDeploy, contractCode := false, 1
	if canDeploy {
		contractCode = 0
	}

	fmt.Printf("[1] 分层：1000×0.01 + 100×1 + 10×60 = %.0f 秒；全做 E2E 是 %.0f 秒，约 %.0f 倍\n", pyramid, allE2E, allE2E/pyramid)
	fmt.Printf("[2] flaky：单条 %.1f%%×%d → %.1f%% 至少红一次；降到 0.01%% → %.1f%%\n", p*100, count, flaky*100, flakyLow*100)
	fmt.Printf("[3] 替身：重构多一次 Get，mock 绿=%t，fake 绿=%t（fake 看行为）\n", mockGreen, fakeGreen)
	fmt.Printf("[4] 覆盖率：cov=%.1f，门槛50→%s(exit%d)，门槛30→%s(exit%d)，漏报→%s(exit%d)\n", cov, strict, strictCode, relaxed, relaxedCode, missed, missedCode)
	fmt.Printf("[5] 回归：新失败→%s(exit%d)，仍失败→%s(exit%d)，已修复→%s(exit%d)\n", pay, payCode, cart, cartCode, coupon, couponCode)
	fmt.Printf("[6] 契约：can-i-deploy=%t → exit%d（改坏字段的生产者不许上线）\n", canDeploy, contractCode)
}
