package main

// 原理版：账号安全账本。正文「原理版：一张能跑的账本」内嵌同一份代码。
// 只做算术，不连任何组件；go run . 即可复跑正文所有数字。

import (
	"fmt"
	"math"
)

func human(sec float64) string {
	switch {
	case sec < 60:
		return fmt.Sprintf("%.0f 秒", sec)
	case sec < 3600:
		return fmt.Sprintf("%.0f 分钟", sec/60)
	case sec < 86400:
		return fmt.Sprintf("%.1f 小时", sec/3600)
	case sec < 86400*365:
		return fmt.Sprintf("%.1f 天", sec/86400)
	default:
		years := sec / 86400 / 365
		if years >= 10000 {
			return fmt.Sprintf("%.0f 万年", years/10000)
		}
		return fmt.Sprintf("%.1f 年", years)
	}
}

func main() {
	fmt.Println("① 密码空间与爆破时间（36 字符集，期望尝试 = 空间/2）")
	for _, n := range []int{6, 8, 10} {
		space := math.Pow(36, float64(n))
		for _, rate := range []float64{10, 1000} {
			fmt.Printf("  %2d 位密码：空间 %.2e，%4.0f 次/秒 → %s\n",
				n, space, rate, human(space/2/rate))
		}
	}

	const attemptsPerAccount = 5
	for _, accounts := range []int{1000, 10000} {
		req := float64(accounts * attemptsPerAccount)
		fmt.Printf("② 锁定 %d 个账号：需要 %.0f 次错误尝试，100 请求/秒 → %s\n",
			accounts, req, human(req/100))
	}

	leaked, reuseRate, days := 1_000_000.0, 0.015, 7.0
	success := leaked * reuseRate
	perHour := leaked / days / 24
	fmt.Printf("③ 撞库：%.0f 万条凭据、复用成功率 %.1f%% → %.0f 个账号被接管\n",
		leaked/10000, reuseRate*100, success)
	fmt.Printf("   分摊到 7 天：每小时 %.0f 次尝试、%.0f 次成功；每个账号只试 1 次 → 按账号限流检出 0\n",
		perHour, perHour*reuseRate)
	fmt.Printf("   1 万个代理 IP 分摊：每 IP 每小时 %.2f 次 → 按 IP 限流也检出 0\n", perHour/10000)
	fmt.Printf("   分摊到 7 天：每小时 %.0f 次新设备成功 vs 示例基线 20 次（%.1f 倍）→ 全局异常可检出\n",
		perHour*reuseRate, perHour*reuseRate/20)
	slow := leaked / 30 / 24
	fmt.Printf("   分摊到 30 天：每小时 %.0f 次成功 vs 示例基线 20 次（%.2f 倍）→ 淹没在噪声里\n",
		slow*reuseRate, slow*reuseRate/20)

	for _, digits := range []int{4, 6} {
		space := math.Pow(10, float64(digits))
		fmt.Printf("④ %d 位验证码：空间 %.0f，限 5 次尝试 → 猜中概率 %.1e\n",
			digits, space, 5/space)
	}
	const smsCost = 0.04
	fmt.Printf("   短信轰炸：10 万条 × $%.2f = $%.0f；按手机号 + IP + 设备三维限流才能压住\n",
		smsCost, 100000*smsCost)

	distKm, minutes := 8000.0, 10.0
	speed := distKm / (minutes / 60)
	fmt.Printf("⑤ 不可能旅行：%.0f km / %.0f 分钟 = %.0f km/h，是客机巡航速度的 %.0f 倍\n",
		distKm, minutes, speed, speed/900)

	for _, coverage := range []float64{0.5, 0.9, 0.99} {
		fmt.Printf("⑥ MFA 覆盖率 %.0f%% → 撞库成功从 %.0f 降到 %.0f\n",
			coverage*100, success, success*(1-coverage))
	}
}
