package main

import "fmt"

// 8 条样本：paid 是标签（是否成交），histCTR 是预测时刻就能拿到的历史点击率，
// finalAmount 是成交之后才知道的金额——拿它当特征就是特征泄漏。
type sample struct {
	id          string
	paid        bool
	histCTR     float64
	finalAmount float64
}

var samples = []sample{
	{"s1", true, 0.12, 120},
	{"s2", true, 0.18, 80},
	{"s3", true, 0.09, 200},
	{"s4", true, 0.15, 60},
	{"s5", false, 0.08, 0},
	{"s6", false, 0.14, 0},
	{"s7", false, 0.05, 0},
	{"s8", false, 0.10, 0},
}

// auc：所有“正样本 vs 负样本”配对里，正样本分数更高的比例；0.5 等于瞎猜，1.0 等于全排对。
func auc(score func(sample) float64) float64 {
	wins, pairs := 0.0, 0.0
	for _, p := range samples {
		if !p.paid {
			continue
		}
		for _, n := range samples {
			if n.paid {
				continue
			}
			pairs++
			sp, sn := score(p), score(n)
			switch {
			case sp > sn:
				wins++
			case sp == sn:
				wins += 0.5 // 打平按半个胜场算
			}
		}
	}
	return wins / pairs
}

func verdict(s float64) string {
	if s >= 0.15 {
		return "≥0.15，展示"
	}
	return "<0.15，不展示"
}

func main() {
	fmt.Printf("离线·正常特征 histCTR             AUC = %.4f\n", auc(func(s sample) float64 { return s.histCTR }))
	fmt.Printf("离线·泄漏特征 finalAmount         AUC = %.4f\n", auc(func(s sample) float64 { return s.finalAmount }))
	fmt.Printf("线上·finalAmount 预测时刻恒为 0    AUC = %.4f\n", auc(func(s sample) float64 { return 0 }))

	// 缺失值两种填法：score = 0.8*ctr + 0.2*price（price 固定 0.5，展示阈值 0.15）
	fmt.Println("")
	fmt.Println("缺失值口径：某物品 ctr7d 缺失，score = 0.8*ctr + 0.2*price（price=0.5，阈值 0.15）")
	offline := 0.8*0.10 + 0.2*0.5
	online := 0.8*0 + 0.2*0.5
	fmt.Printf("  离线填训练均值 0.10 → score=%.2f（%s）\n", offline, verdict(offline))
	fmt.Printf("  线上误填 0        → score=%.2f（%s）\n", online, verdict(online))
}
