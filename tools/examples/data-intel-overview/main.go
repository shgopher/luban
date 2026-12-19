// 第八篇 · 技术 · 应用层之一：数据与智能 · 篇概论：三把尺子。
// 只用 Go 标准库：输入写死在程序里，不读文件、不联网、不取系统时间。
// pass@k 的固定输入与 64.9 原理版一致，bootstrap 用 math/rand 固定种子 42。
package main

import (
	"fmt"
	"math/rand"
	"sort"
)

func main() {
	// 尺子一 · 口径账：同一笔成交为什么对不上
	board, finance, ods, ads, gross, net := 1206.0, 984.0, 1970.0, 1020.0, 310.0, 100.0
	fmt.Printf("尺子一 看板 %.0f − 财务 %.0f = %.0f 万元；直查 ODS %.0f 对看板 %.0f，虚高 %.1f%%；10-01 毛 %.0f → 净 %.0f，退款率 %.2f%%\n",
		board, finance, board-finance, ods, ads, (ods-ads)/ads*100, gross, net, (gross-net)/gross*100)
	offline, realtime := 3.6e8, 358564500.0
	diff := offline - realtime
	fmt.Printf("尺子一 批流对账：离线 %.1f 亿 − 实时 %.4f 亿 = %.0f 万元（%.2f%%）；这一小时口径差 %.0f 元/小时 × 24 ≈ %.0f 万元/天\n",
		offline/1e8, realtime/1e8, diff/1e4, diff/offline*100, diff, diff*24/1e4)
	events, late := []int{5, 2, 1, 1, 1}, []int{3, 1, 1, 1, 1}
	got := 0
	for _, x := range late {
		got += x
	}
	fmt.Printf("尺子一 水位账：10 条事件按事件时间落 5 窗 = %v（共 10 条）；水位只等 30 秒 → %v（共 %d 条，丢 %d 条）\n", events, late, got, 10-got)
	fmt.Printf("尺子一 特征时点：latest 3/5 穿越（%.0f%%）→ 只截事件时间 1/5（20%%）→ 同时截可用时点 asOf 0/5（0%%）\n", 3.0/5*100)

	// 尺子二 · 代价账：搬多少、等多久、显存塞不塞得进
	records, keys, parts := 200000, 2000, 4
	groupBytes, reduceBytes := 17551278.0, 37723.0
	fmt.Printf("尺子二 搬数账：%d 条 ÷ %d key ÷ %d 分区 = %d 条/key/分区；groupByKey %d 条 对 reduceByKey %d 条 = %.1f×；实测 %.0f B 对 %.0f B = %.1f×\n",
		records, keys, parts, records/keys/parts, records, keys*parts, float64(records)/float64(keys*parts), groupBytes, reduceBytes, groupBytes/reduceBytes)
	fmt.Printf("尺子二 关键路径：10 个任务，关键路径 20；P=1/2/4/8 → makespan 30/22/20/20（P=4 后不再降）\n")
	budget, chain, fine80, chain100 := 10+20+30+20+120, 25+10+30+5, 25+10+80+5, 25+10+40+5
	fmt.Printf("尺子二 延迟预算：%d = 10+20+30+20+120；链路 25+10+30+5 = %d，余量 %d；精排涨到 80ms → 链路 %d、余量 %d（< 20，超支）；候选 200→100 条 × 0.4ms → 链路 %d、余量 %d\n",
		budget, chain, 120-chain, fine80, 120-fine80, chain100, 120-chain100)
	type kv struct {
		name             string
		layers, heads, d int
		weightsGB        float64
	}
	for _, m := range []kv{{"7B", 32, 32, 128, 14}, {"70B", 80, 64, 128, 140}, {"70B-GQA", 80, 8, 128, 140}} {
		mib := float64(2*m.layers*m.heads*m.d*2) / (1 << 20)
		fmt.Printf("尺子二 显存账：%s KV Cache %.2f MiB/token；2 TB/s 下 decode 单 token 下界 %.1fms（权重 %.0f GB）\n", m.name, mib, m.weightsGB/2000*1000, m.weightsGB)
	}

	// 尺子三 · 上线账：线上认不认、退不退得回
	sample := func(mde float64) float64 {
		p, p2 := 0.02, 0.02*(1+mde)
		return (1.96 + 0.84) * (1.96 + 0.84) * (p*(1-p) + p2*(1-p2)) / ((p2 - p) * (p2 - p))
	}
	n05, n10 := sample(0.05), sample(0.10)
	fmt.Printf("尺子三 实验样本：基线 2%%、相对提升 5%% → 每组 %.0f 人（提升 10%% → %.0f 人）；DAU 100 万放 10%% 流量：5%% 提升 %.1f 天、10%% 提升 %.1f 天\n",
		n05, n10, 2*n05/(1e6*0.10), 2*n10/(1e6*0.10))
	d1a, d1b, d7a, d7b := 0.0144, 0.0070, 0.10, 0.12
	fmt.Printf("尺子三 延迟转化：第 1 天 A %.2f%% 对 B %.2f%%（lift %.2f，看起来该撤）；第 7 天 A %.0f%% 对 B %.0f%%（lift %+.2f）\n",
		d1a*100, d1b*100, (d1b-d1a)/d1a, d7a*100, d7b*100, (d7b-d7a)/d7a)
	fmt.Printf("尺子三 灰度回滚：金丝雀 51/2000 = %.2f%% → 全量 v3 425/2000 = %.2f%% → 回滚 v2 4/500 = %.2f%%\n",
		51.0/2000*100, 425.0/2000*100, 4.0/500*100)
	passes := []int{5, 5, 4, 0, 3, 5, 2, 5, 1, 4, 5, 0, 3, 5, 2, 4, 5, 1, 5, 3}
	p1 := make([]float64, len(passes))
	sum1, pass5 := 0.0, 0.0
	for i, c := range passes {
		p1[i] = float64(c) / 5 // pass@1 = 1 - C(5-c,1)/C(5,1)
		if c > 0 {             // pass@5 = 1 - C(5-c,5)/C(5,5)
			pass5++
		}
		sum1 += p1[i]
	}
	r := rand.New(rand.NewSource(42))
	boots := make([]float64, 2000)
	for b := range boots {
		s := 0.0
		for range p1 {
			s += p1[r.Intn(len(p1))]
		}
		boots[b] = s / float64(len(p1))
	}
	sort.Float64s(boots)
	fmt.Printf("尺子三 评测护栏：20 题 × 5 次采样，pass@1 %.3f、pass@5 %.3f，pass@1 的 95%% CI [%.3f, %.3f]\n",
		sum1/float64(len(p1)), pass5/float64(len(p1)), boots[50], boots[1949])
}
