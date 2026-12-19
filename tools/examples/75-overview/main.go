// 第 75 章概论「五笔账」：把 75.1–75.5 的关键数字用 Go 标准库复算一遍。
//
// 边界说明：输入来自各节已经保存的实测 / 仿真回显（75.1 的安全库存、再订货点、
// 预测 MAPE 与牛鞭放大；75.2 的 3 单 2 仓手算、ATP 口径与 200 单三策略仿真；
// 75.3 的四种库位/波次组合、人效与盘点延迟；75.4 的 800 单三种 ETA 方法；
// 75.5 的 800 单两种处置策略、42 元分界线与异常赔付）。本程序不重新连
// PostgreSQL / Redis，也不重新跑大仿真，只把公式、比值和口径复算一遍并断言，
// 确认概论正文里的每个数都能对上各节原始输出。
//
// 跑法：go run .
package main

import (
	"fmt"
	"math"
)

func mustEqInt(label string, got, want int) {
	if got != want {
		panic(fmt.Sprintf("%s: got %d, want %d", label, got, want))
	}
}

// mustEqFloat 允许 0.05 的误差：正文按一位小数或整数写数字（如 109.89 写成 110，
// 20.42 写成 20.4）。
func mustEqFloat(label string, got, want float64) {
	if math.Abs(got-want) > 0.05 {
		panic(fmt.Sprintf("%s: got %v, want %v", label, got, want))
	}
}

func round1(x float64) float64 {
	return math.Round(x*10) / 10
}

// §75.1 计划：安全库存、再订货点、预测 MAPE 与四级链牛鞭放大。
func account1() {
	const meanD, sdD, lt, z = 108.5, 17.82, 14.0, 1.65
	ss := z * sdD * math.Sqrt(lt)
	s := meanD*lt + ss
	mustEqFloat("75.1 安全库存", round1(ss), 110.0)
	mustEqFloat("75.1 再订货点", math.Round(s), 1629)

	// 预测 MAPE：4 周移动平均 16.7%、季节朴素 11.8%（75.1 原始输出）。
	mapeMA, mapeSN := 16.7, 11.8
	mustEqFloat("75.1 MAPE 差", round1(mapeMA-mapeSN), 4.9)

	// 四级链牛鞭：每级环比 1.62 / 1.75 / 1.86 / 1.94；相对末端 10.18 倍，
	// 共享末端需求后 4.96 倍（75.1 原始输出）。先验证「环比连乘 ≈ 累计放大」。
	levels := []float64{1.62, 1.75, 1.86, 1.94}
	prod := 1.0
	for _, v := range levels {
		prod *= v
	}
	if math.Abs(prod-10.18) > 0.1 {
		panic(fmt.Sprintf("75.1 牛鞭环比连乘 %v 与 10.18 对不上", prod))
	}
	const bull, shared = 10.18, 4.96
	cut := (bull - shared) / bull * 100
	mustEqFloat("75.1 信息共享削减比例", round1(cut), 51.3)

	fmt.Printf("[1] 计划 需求均值 %.1f、σ %.1f、LT %.0f 天、z %.2f → 安全库存 %.1f 件、再订货点 %.0f 件；MAPE 移动平均 %.1f%% → 季节朴素 %.1f%%（差 %.1f 个百分点）；4 级牛鞭 1.62→1.94x，相对末端 %.2fx，共享末端需求后 %.2fx（降 %.1f%%）\n",
		meanD, sdD, lt, z, round1(ss), math.Round(s), mapeMA, mapeSN, mapeMA-mapeSN, bull, shared, round1(cut))
}

// §75.2 履约：3 单 2 仓的手算、ATP 口径与 200 单三策略结果。
func account2() {
	// 一个包裹的运费 = 首重 8 元 + 续重 2 元/kg（每件 0.5kg）+ 0.006 元/km·件 + 操作 3 元/件。
	cost := func(km, qty int) float64 {
		return 8 + 2*float64(qty)*0.5 + 0.006*float64(km)*float64(qty) + 3*float64(qty)
	}
	o1 := cost(180, 1) // 杭州 → 上海仓 180km，A×1
	o2a := cost(20, 1) // 上海 → 上海仓 20km，A×1
	o2b := cost(1450, 1)
	o2 := o2a + o2b + 12 // 拆两个包裹，加 12 元拆单费
	mustEqFloat("75.2 O1 运费", round1(o1*100)/100, 13.08)
	mustEqFloat("75.2 O2 运费", round1(o2*100)/100, 44.82)

	// 库存分配口径：ATP = 现存量 − 预占 − 安全库存；每单 3 件。
	const onHand, reserved, safety, perOrder = 100, 30, 0, 3
	atp := onHand - reserved - safety
	ordersATP := atp / perOrder
	remATP := atp % perOrder
	ordersOnHand := onHand / perOrder
	oversold := ordersOnHand - ordersATP
	mustEqInt("75.2 ATP", atp, 70)
	mustEqInt("75.2 ATP 放行单数", ordersATP, 23)
	mustEqInt("75.2 ATP 余件", remATP, 1)
	mustEqInt("75.2 现存量放行单数", ordersOnHand, 33)
	mustEqInt("75.2 超卖单数", oversold, 10)
	mustEqInt("75.2 超卖件数", oversold*perOrder, 30)

	// 200 单三策略：运费 / 单、单均总成本、未履约单。
	type strat struct {
		name            string
		freight, total  float64
		unfulfilled     int
	}
	a := strat{"A 单仓优先", 49.7, 62.2, 16}
	b := strat{"B 时效优先", 50.4, 66.7, 0}
	c := strat{"C 成本优先", 49.0, 66.0, 0}
	mustEqFloat("75.2 B-A 运费差", round1(b.freight-a.freight), 0.7)
	mustEqFloat("75.2 B-A 总成本差", round1(b.total-a.total), 4.5)
	mustEqFloat("75.2 A 未履约分摊", round1(200*(b.total-a.total)/float64(a.unfulfilled)), 56.3)

	fmt.Printf("[2] 履约 O1 上海仓 180km %.2f 元；O2 拆 2 包裹 20km %.2f + 1450km %.2f + 拆单费 12 = %.2f 元；ATP=100−30−0=%d → 放行 %d 单余 %d 件，按现存量放行 %d 单超卖 %d 单(%d 件)；200 单仿真 A %.1f/%.1f 元未履约 %d 单、B %.1f/%.1f 元、C %.1f/%.1f 元，B 运费只比 A 贵 %.1f 元\n",
		o1, o2a, o2b, o2, atp, ordersATP, remATP, ordersOnHand, oversold, oversold*perOrder,
		a.freight, a.total, a.unfulfilled, b.freight, b.total, c.freight, c.total, b.freight-a.freight)
}

// §75.3 仓储：四种库位/波次组合的人效与三种盘点的差异发现延迟。
func account3() {
	type combo struct {
		name        string
		walkM       float64
		sec         float64
		perHour     float64
	}
	combos := []combo{
		{"随机库位 + 单订单拣选", 168.8, 176.3, 20.4},
		{"ABC 库位 + 单订单拣选", 125.7, 140.4, 25.6},
		{"ABC 库位 + 8 单波次", 31.0, 41.4, 87.0},
		{"随机库位 + 8 单波次", 32.3, 42.5, 84.8},
	}
	for _, c := range combos {
		got := 3600 / c.sec
		if math.Abs(got-c.perHour) > 0.15 {
			panic(fmt.Sprintf("75.3 %s 人效 %.2f 与 %.1f 对不上", c.name, got, c.perHour))
		}
	}
	abcGain := (combos[1].perHour - combos[0].perHour) / combos[0].perHour * 100
	walkCut := (combos[0].walkM - combos[2].walkM) / combos[0].walkM * 100
	multi := combos[2].perHour / combos[0].perHour
	mustEqFloat("75.3 ABC 提升", round1(abcGain), 25.5)
	mustEqFloat("75.3 波次削减行走", round1(walkCut), 81.6)
	mustEqFloat("75.3 波次人效倍数", round1(multi), 4.3)

	// 盘点差异发现延迟：全盘 30 天一循环、循环盘点 A 类 1000 个每周 + 4000 个每月、
	// 动碰盘点每日 400 个且拣完即盘。
	fullDelay := 30.0 / 2
	perDay := 1000.0/7 + 4000.0/30
	cycleDelay := (5000.0 / perDay) / 2
	mustEqFloat("75.3 全盘延迟", round1(fullDelay), 15.0)
	mustEqFloat("75.3 循环盘点延迟", round1(cycleDelay), 9.1)
	const dynamicDelay = 1.0

	fmt.Printf("[3] 仓储 500 单：① 随机+单订单 %.1fm/单 %.1fs → %.1f 单/人时；② ABC %.1fm %.1fs → %.1f；③ ABC+8 单波次 %.1fm %.1fs → %.1f；④ 随机+波次 %.1fm %.1fs → %.1f；ABC +%.1f%%、波次削减行走 %.1f%% 且人效 %.1fx；盘点发现延迟 全盘 %.0f 天 / 循环 %.1f 天 / 动碰 %.0f 天\n",
		combos[0].walkM, combos[0].sec, combos[0].perHour,
		combos[1].walkM, combos[1].sec, combos[1].perHour,
		combos[2].walkM, combos[2].sec, combos[2].perHour,
		combos[3].walkM, combos[3].sec, combos[3].perHour,
		round1(abcGain), round1(walkCut), round1(multi),
		fullDelay, round1(cycleDelay), dynamicDelay)
}

// §75.4 运输：800 单三种 ETA 方法的误差、95% 承诺与预警召回。
func account4() {
	const total = 800
	const onTimePct, m1MAE, m1P90, m1Prom, m2MAE, m2P90, m2Prom, m3MAE, m3P90, m3Prom = 94, 30.8, 45.0, 100.1, 10.9, 21.1, 100.1, 7.2, 13.1, 79.7
	onTime := total * onTimePct / 100
	late := total - onTime
	mustEqInt("75.4 按时单数", onTime, 752)
	mustEqInt("75.4 超时单数", late, 48)
	mustEqFloat("75.4 M1/M2 承诺相同", m1Prom, m2Prom)
	mustEqFloat("75.4 承诺缩短小时", round1(m1Prom-m3Prom), 20.4)
	mustEqFloat("75.4 MAE 缩短", round1(m1MAE-m3MAE), 23.6)
	const m3Recall = 50

	fmt.Printf("[4] 运输 800 单：平均 67.1h、P90 82.2h、达成率 %d%%（%d 单按时 / %d 单超时）；M1 固定 96h MAE %.1fh / 95%% 承诺 %.1fh；M2 分段均值 %.1fh / %.1fh；M3 分位初值+到分拨更新 %.1fh / %.1fh（少 %.1fh），预警召回 %d%%\n",
		onTimePct, onTime, late, m1MAE, m1Prom, m2MAE, m2Prom, m3MAE, m3Prom, m1Prom-m3Prom, m3Recall)
}

// §75.5 逆向：800 单两种处置策略、42 元仅退款分界线与异常赔付占比。
func account5() {
	const orders, returnRate, price = 10000, 0.08, 100.0
	returns := int(orders * returnRate)
	mustEqInt("75.5 退货单数", returns, 800)
	reasons := []int{357, 158, 151, 91, 43}
	sum := 0
	for _, n := range reasons {
		sum += n
	}
	mustEqInt("75.5 原因合计", sum, returns)

	goodsTotal := float64(returns) * price
	const aCost, aRecover, bCost, bRecover = 13600.0, 32400.0, 5637.0, 41355.0
	aNet := goodsTotal - aRecover + aCost // 货值 - 回收 + 处理成本
	bNet := goodsTotal - bRecover + bCost
	mustEqFloat("75.5 A 净损失", aNet, 61200)
	mustEqFloat("75.5 B 净损失", bNet, 44282)
	mustEqFloat("75.5 A 回收率", round1(aRecover/goodsTotal*100), 40.5)
	mustEqFloat("75.5 B 回收率", round1(bRecover/goodsTotal*100), 51.7)
	diff := aNet - bNet
	mustEqFloat("75.5 少损失", diff, 16918)
	mustEqFloat("75.5 少损失比例", round1(diff/aNet*100), 27.6)

	// 仅退款分界线：处理成本 17 元 ÷ 回收率 40.5%。
	breakeven := 17.0 / (aRecover / goodsTotal)
	mustEqFloat("75.5 仅退款分界线", round1(breakeven), 42.0)

	// 异常件赔付：丢件 10×300 + 破损 20×80 + 超时 20×5；正向运费 8 元×10000 单。
	claims := 10*300 + 20*80 + 20*5
	freight := 8.0 * orders
	mustEqInt("75.5 异常赔付", claims, 4700)
	mustEqFloat("75.5 赔付占运费", round1(float64(claims)/freight*100), 5.9)

	fmt.Printf("[5] 逆向 %d 单（退货率 %.0f%%、货值 %.0f 元）：原因 无理由 357 / 尺码 158 / 质量 151 / 破损 91 / 其他 43；全回中心仓净损失 %.0f 元（回收率 %.1f%%）→ 分级处置 %.0f 元（回收率 %.1f%%），少损失 %.0f 元（%.1f%%）；仅退款分界线 17÷%.3f ≈ %.0f 元；异常赔付 %d 元占正向运费 %.0f 元的 %.1f%%\n",
		returns, returnRate*100, price, aNet, aRecover/goodsTotal*100, bNet, bRecover/goodsTotal*100, diff, diff/aNet*100, aRecover/goodsTotal, breakeven, claims, freight, float64(claims)/freight*100)
}

func main() {
	account1()
	account2()
	account3()
	account4()
	account5()
}