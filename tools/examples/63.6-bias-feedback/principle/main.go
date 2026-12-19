package main

import "fmt"

// 两个物品：A 内容更好，B 暂时被放在第一位。
// 所有数字都用「期望值」算，避免随机噪声掩盖因果，方便和手算逐行对账。
var names = [2]string{"A", "B"}
var trueCTR = [2]float64{0.10, 0.05}
var posFactor = [2]float64{1.0, 0.3} // 第 1/2 位被用户看到并点击的系数（倾向）

const (
	rounds    = 5
	topImp    = 8000 // 每轮 10,000 次曝光里，排第一拿 80%，排第二拿 20%
	bottomImp = 2000
)

type stat struct {
	imp [2]float64 // imp[位置]
	clk [2]float64
}

// 一轮曝光：给定当前排序和探索率，把期望曝光与点击记进账本。
func playRound(order [2]int, explore float64, st *[2]stat) {
	first, second := order[0], order[1]
	// 正常流量按当前排序；探索流量把两个位置对调。
	st[first].imp[0] += topImp * (1 - explore)
	st[first].imp[1] += bottomImp * explore
	st[second].imp[0] += topImp * explore
	st[second].imp[1] += bottomImp * (1 - explore)

	// 每个位置的点击数 = 该位置曝光 × 物品真实 CTR × 位置系数。
	st[first].clk[0] += topImp * (1 - explore) * trueCTR[first] * posFactor[0]
	st[first].clk[1] += bottomImp * explore * trueCTR[first] * posFactor[1]
	st[second].clk[0] += topImp * explore * trueCTR[second] * posFactor[0]
	st[second].clk[1] += bottomImp * (1 - explore) * trueCTR[second] * posFactor[1]
}

// 估计一个物品的 CTR：raw 直接用日志点击数除以曝光数；
// ips 把第 2 位的点击除以倾向 0.3，还原成「如果在第一位会有多高」。
func score(s stat, ips bool) float64 {
	totalImp := s.imp[0] + s.imp[1]
	if totalImp == 0 {
		return 0
	}
	if !ips {
		return (s.clk[0] + s.clk[1]) / totalImp
	}
	return (s.clk[0]/posFactor[0] + s.clk[1]/posFactor[1]) / totalImp
}

func run(label string, explore float64, ips bool) {
	var st [2]stat
	order := [2]int{1, 0} // 初始：B 第一，A 第二（运营置顶 / 冷启动）
	fmt.Printf("\n--- %s ---\n", label)
	for r := 1; r <= rounds; r++ {
		playRound(order, explore, &st)
		sA, sB := score(st[0], ips), score(st[1], ips)
		fmt.Printf("第 %d 轮：排序 %s>%s；累计曝光 A=%.0f B=%.0f；估计 CTR A=%.2f%% B=%.2f%%\n",
			r, names[order[0]], names[order[1]], st[0].imp[0]+st[0].imp[1], st[1].imp[0]+st[1].imp[1], sA*100, sB*100)
		// 下一轮按估计 CTR 从高到低排序；相同则 A 在前。
		if sB > sA {
			order = [2]int{1, 0}
		} else {
			order = [2]int{0, 1}
		}
	}
	totalA := st[0].imp[0] + st[0].imp[1]
	totalB := st[1].imp[0] + st[1].imp[1]
	fmt.Printf("5 轮结束：A 曝光 %.0f（%.1f%%），B 曝光 %.0f（%.1f%%）\n",
		totalA, totalA/(totalA+totalB)*100, totalB, totalB/(totalA+totalB)*100)
}

func main() {
	fmt.Println("=== 原理版：2 个物品，5 轮，每轮 10,000 次曝光（期望值）===")
	fmt.Printf("真实 CTR：A=%.0f%%，B=%.0f%%；位置系数：第 1 位 %.2f，第 2 位 %.2f\n",
		trueCTR[0]*100, trueCTR[1]*100, posFactor[0], posFactor[1])
	fmt.Println("初始排序：B 第一，A 第二")
	run("策略 1：纯按日志 CTR 排序（无探索，无 IPS）", 0, false)
	run("策略 2：5% 探索流量，但按原始 CTR 排序（不做 IPS）", 0.05, false)
	run("策略 3：5% 探索流量 + IPS 校正", 0.05, true)
}
