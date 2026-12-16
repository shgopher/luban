package main

// 原理版：把「跨边界比例」这一步用固定输入走一遍，纯标准库，无网络无随机。
// 同一份输入在任意机器上打印同一串数字，读者可用纸笔逐步复核。

import "fmt"

// 活动→边界：来自业务能力地图的归属。7 个活动映射到 5 个边界。
var act2b = map[string]string{
	"提交订单": "订单中心", "支付": "订单中心",
	"锁库存": "库存中心", "拣货": "履约中心", "发货": "履约中心",
	"信用审核": "风控中心", "信用复核": "风控中心", "记账": "财务中心",
}

type flow struct{ from, to string }

// 5 条流程流转；前 4 条跨边界，最后一条在风控中心内部。
var flows = []flow{
	{"提交订单", "锁库存"},
	{"锁库存", "拣货"},
	{"信用审核", "发货"},
	{"发货", "记账"},
	{"信用审核", "信用复核"},
}

func main() {
	const totalCap, mapped, threshold = 9, 7, 0.60
	cross := 0
	touched := map[string]int{}
	pairs := []string{}
	for _, f := range flows {
		a, b := act2b[f.from], act2b[f.to]
		if a == "" || b == "" {
			panic("活动未映射：" + f.from + "→" + f.to)
		}
		// 同一条流转里，同一个边界只记一次碰到（防同边界流转重复计数）。
		seen := map[string]bool{a: true, b: true}
		for d := range seen {
			touched[d]++
		}
		if a != b {
			cross++
			pairs = append(pairs, a+"→"+b)
		}
	}
	ratio := float64(cross) / float64(len(flows))
	verdict := "可接受"
	if ratio > threshold {
		verdict = "需重组"
	}
	fmt.Printf("能力总数=%d 已映射活动=%d 未映射能力=%d\n", totalCap, mapped, totalCap-mapped)
	fmt.Printf("流程流转=%d 跨边界流转=%d 跨边界比例=%.0f%% 判定=%s(阈值%.0f%%)\n",
		len(flows), cross, ratio*100, verdict, threshold*100)
	fmt.Println("边界间调用对：")
	for _, p := range pairs {
		fmt.Println("  " + p)
	}
	busiest, n := "", 0
	for d, c := range touched {
		if c > n {
			busiest, n = d, c
		}
	}
	fmt.Printf("最忙边界：%s 被%d条流转碰到\n", busiest, n)
}
