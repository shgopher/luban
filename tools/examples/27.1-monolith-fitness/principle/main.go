package main

// 原理版：把「共享发布通道」算成 M/M/1 排队。
// 只回答一件事：几条变更流挤一个发布窗口时，等待时间怎么暴涨。
// 不依赖任何组件，go run main.go 即可跑。

import "fmt"

func main() {
	const perTeamPerDay = 2.0 // 每团队每天发布 2 次（假设）
	const windowMin = 20.0    // 每次发布占用 20 分钟（构建+测试+审批+观察）
	const dayMin = 24.0 * 60  // 一天的分钟数

	// μ：服务率 = 1 / 单次服务时间，表示「一分钟能办完几次发布」
	mu := 1 / windowMin
	fmt.Printf("服务率 μ = 1/%.0f = %.5f 次/分钟\n", windowMin, mu)
	// 临界点：ρ=1 → teams = μ / (每团队每天次数/天分钟) = μ×天分钟/每团队每天次数
	critTeams := mu * dayMin / perTeamPerDay
	fmt.Printf("临界团队数 = μ×天分钟/每团队每天次数 = %.2f×%.0f/%.0f = %.0f\n\n",
		mu, dayMin, perTeamPerDay, critTeams)

	fmt.Printf("%-6s %-9s %-9s %-9s %-11s %s\n",
		"团队数", "发布/天", "到达率λ", "利用率ρ", "排队Wq(min)", "状态")
	for _, teams := range []float64{1, 5, 12, 24, 36, 48} {
		perDay := teams * perTeamPerDay
		lambda := perDay / dayMin // 到达率 λ：一分钟来几次发布
		rho := lambda / mu        // 利用率 ρ：通道有多忙，= λ/μ
		if rho >= 1 {
			fmt.Printf("%-6.0f %-9.0f %-9.5f %-9.2f %-11s %s\n",
				teams, perDay, lambda, rho, "∞", "队列发散(ρ≥1)")
			continue
		}
		wq := rho / (mu - lambda) // M/M/1 平均排队时间 Wq
		state := "顺畅"
		if rho >= 0.7 {
			state = "接近饱和"
		}
		fmt.Printf("%-6.0f %-9.0f %-9.5f %-9.2f %-11.1f %s\n",
			teams, perDay, lambda, rho, wq, state)
	}
	fmt.Println("\n手算核对(24 团队): λ=48/1440=0.03333, μ=0.05, ρ=0.03333/0.05=0.67,")
	fmt.Println("Wq=0.67/(0.05-0.03333)=40.0 分钟 —— 与表中 24 那一行一致。")
}
