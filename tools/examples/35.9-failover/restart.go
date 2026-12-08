package main

import "fmt"

// 自动重启的三种防抖规则。采样间隔 10s，阈值 500ms；
// 同一天重启上限 5 次，超过就冻结自动重启、转人工。
const (
	sampleEvery = 10
	threshold   = 500
	dailyCap    = 5
)

var samples = []int{
	120, 130, 720, 140, 150, // 一个孤立尖峰（第 2 个点）
	730, 125, 740, 130, 760, // 零散超阈值
	770, 780, 140, 150, 790, // 连续 3 个点
	160, 170, 180, 190, 120,
}

func runRestart() {
	fmt.Println("场景：每 10s 采一次接口平均耗时（ms），阈值 500ms；两次重启至少隔 50s；单实例一天重启上限 5 次")
	fmt.Printf("采样序列：%v\n\n", samples)

	type rule struct {
		name    string
		trigger func(i int) bool
	}
	rules := []rule{
		{"单点超阈值就重启", func(i int) bool { return samples[i] > threshold }},
		{"连续 3 个点超阈值", func(i int) bool {
			if i < 2 {
				return false
			}
			return samples[i] > threshold && samples[i-1] > threshold && samples[i-2] > threshold
		}},
		{"5 个点里 ≥3 个点超阈值", func(i int) bool {
			if i < 4 {
				return false
			}
			n := 0
			for k := i - 4; k <= i; k++ {
				if samples[k] > threshold {
					n++
				}
			}
			return n >= 3
		}},
	}

	fmt.Printf("%-26s %-8s %s\n", "规则", "重启次数", "重启时刻（秒）")
	for _, rl := range rules {
		times := []int{}
		last := -100
		for i := range samples {
			// 两次重启之间至少隔 5 个采样点，模拟重启后观察期
			if rl.trigger(i) && (i-last)*sampleEvery >= 50 {
				times = append(times, i*sampleEvery)
				last = i
			}
		}
		fmt.Printf("%-26s %-10d %v\n", rl.name, len(times), times)
		if len(times) > dailyCap {
			fmt.Printf("  → 超过当天上限 %d 次：第 %d 次之后冻结自动重启，转人工查根因\n",
				dailyCap, dailyCap)
		}
	}

	fmt.Println("\n读数：单点规则重启 3 次（20/70/140s），每次都可能把一次 GC 抖动变成重启；")
	fmt.Println("连续 3 点最保守，只在 110s 动一次；5 取 3 在 90s 就动手，比连续 3 点早 20s，")
	fmt.Println("但 140s 那次窗口里有 3 个超阈值点、中间隔了两个回落点，它仍然重启——")
	fmt.Println("这就是用少量误判换灵敏度的价格。两次重启之间留 50s 观察期，避免重启刚完又触发。")
}
