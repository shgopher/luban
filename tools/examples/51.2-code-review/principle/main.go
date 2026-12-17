package main

import "fmt"

// M/M/1 评审队列：λ 是 PR 到达率（个/小时），μ 是消化率（个/小时），ρ=λ/μ 是利用率。
// 稳态下等待时间 = ρ/(1-ρ) × 单个 PR 的评审分钟；ρ>=1 时队列发散，永远排不完。
// cap 是团队每小时能评的代码行数：人数 × 400 行/小时。
func wait(lam, size, cap float64) (rho, queue, lead, human float64) {
	mu := cap / size
	rho = lam / mu
	if rho >= 1 {
		return rho, -1, -1, 0
	}
	service := 60 / mu
	human = size * cap * 60 / (400 * 400)
	return rho, rho / (1-rho) * service, service / (1-rho), human
}

func main() {
	fmt.Println("λ=1.28 PR/小时（每天 10 个 PR / 8 小时）；400 行/小时/人")
	fmt.Printf("%-18s %5s %11s %11s %9s\n", "场景", "ρ", "排队(分)", "停留(分)", "人力(分)")
	for _, c := range []struct {
		name       string
		size, cap  float64
	}{
		{"250行 1人", 250, 400},
		{"125行 1人", 125, 400},
		{"62行 1人", 62, 400},
		{"250行 2人", 250, 800},
	} {
		rho, q, lead, h := wait(1.28, c.size, c.cap)
		fmt.Printf("%-18s %5.2f %10.1f %10.1f %9.1f\n", c.name, rho, q, lead, h)
	}
	rho, q, lead, _ := wait(1.50, 250, 400)
	fmt.Printf("\nλ=1.50 时 250行 1人：ρ=%.4f 排队=%.1f 分 停留=%.1f 分（ρ→1，等待爆炸）\n", rho, q, lead)
}
