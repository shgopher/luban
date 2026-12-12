// 第 36 章 灾备 · 概论：把「预算阶梯」的单价亲手算一遍。
//
// 输入只用四个档位的成本倍数与年停机小时，两者都取自 36.4 的拓扑账：
//   单中心 + 异地冷备 1.0× / 34.8h
//   同城双活 + 异地冷备 2.1× / 2.0h
//   两地三中心       3.1× / 0.1h
//   三地五中心       5.2× / 0.04h
// 单价 = 多花的成本倍数 ÷ 年停机减少量；它回答「每少停一小时要付多少钱」。
// 这里只做加减除，不连数据库、不依赖第三方包，go run . 即可复跑。
package main

import "fmt"

type level struct {
	name  string
	cost  float64 // 成本倍数，单中心记作 1.0×
	hours float64 // 年停机小时
}

func main() {
	ladder := []level{
		{"单中心 + 异地冷备", 1.0, 34.8},
		{"同城双活 + 异地冷备", 2.1, 2.0},
		{"两地三中心（异地同步）", 3.1, 0.1},
		{"三地五中心", 5.2, 0.04},
	}

	fmt.Println("【一级阶梯】档位 / 成本 / 年停机")
	for _, lv := range ladder {
		fmt.Printf("  %s：%.1f×，%5.2f 小时\n", lv.name, lv.cost, lv.hours)
	}

	fmt.Println("\n【相邻两档的单价】多花 ÷ 少停 = 每少停 1 小时的成本")
	for i := 1; i < len(ladder); i++ {
		prev, cur := ladder[i-1], ladder[i]
		dc := cur.cost - prev.cost
		dh := prev.hours - cur.hours
		fmt.Printf("  %s → %s：+%.1f× ÷ %.2fh = %.2f×/h\n",
			prev.name, cur.name, dc, dh, dc/dh)
	}

	// 最后一步单独看：0.06 小时的差，除以 2.1 倍成本，单价陡增。
	last, prev := ladder[3], ladder[2]
	fmt.Printf("\n【最贵的一步】%s → %s：+%.1f× 只换来 %.2f 小时，单价 %.0f×/h\n",
		prev.name, last.name, last.cost-prev.cost, prev.hours-last.hours,
		(last.cost-prev.cost)/(prev.hours-last.hours))
	fmt.Println("读法：单价跳一个量级，说明这一级只有在「停机按分钟赔钱」时才值得。")
}
