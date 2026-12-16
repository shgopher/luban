// 4.7 原理版：把「风险排序 + 止损线」压成一组可手算的判定。
// 输入固定，输出逐字确定；正文的手算表与这里三处对齐。
package main

import (
	"fmt"
	"sort"
)

// risk 是一条风险：年概率 p、单次损失 loss（万元）、减轻成本 cost（万元）。
type risk struct {
	name string
	p    float64
	loss float64
	cost float64
}

// 年期望损失 EL = 概率 × 单次损失。P 和 L 都由评审给定，这里只做算术。
func el(r risk) float64 { return r.p * r.loss }

// decide：EL 小于减轻成本就「接受 + 登记」，否则「减轻」。这是第 0 章口径，
// 不引入「规避 / 转移」——那两条靠收益比较和合同条款，不在这段算术里。
func decide(r risk) string {
	if el(r) < r.cost {
		return "接受+登记"
	}
	return "减轻"
}

// p99 序列：每天一个观测值，单位毫秒；500ms 是阈值，连续 3 天超阈才触发。
// 观测值是构造的，用来演示「同一组数，宽松规则先叫、严格规则晚叫」。
var p99 = []float64{420, 480, 530, 610, 520, 505, 460, 445, 430, 415}

const threshold = 500.0
const needDays = 3

// countFirstTrigger 返回首次满足「连续 needDays 天 > threshold」的天号（从 1 起），没有则 0。
func countFirstTrigger(xs []float64) int {
	run := 0
	for i, v := range xs {
		if v > threshold {
			run++
			if run == needDays {
				return i + 1
			}
		} else {
			run = 0
		}
	}
	return 0
}

func main() {
	// 四条风险，数字为演示构造值，不是任何真实项目的统计。
	risks := []risk{
		{"选型风险", 0.30, 200, 40},   // EL=60，减轻
		{"人才风险", 0.10, 500, 80},   // EL=50，减轻
		{"锁定风险", 0.05, 400, 40},   // EL=20，接受
		{"维护风险", 0.20, 50, 20},    // EL=10，接受
	}
	sort.Slice(risks, func(i, j int) bool { return el(risks[i]) > el(risks[j]) })

	fmt.Println("== 风险排序：EL = P x L ==")
	for i, r := range risks {
		fmt.Printf("%d %-8s P=%.2f L=%.0f万 cost=%.0f万 EL=%6.2f万  %s\n",
			i+1, r.name, r.p, r.loss, r.cost, el(r), decide(r))
	}

	fmt.Println("== 止损线：连续 3 天 P99 > 500ms ==")
	// 宽松规则：任何一天超阈就叫；严格规则：连续 3 天才叫。
	firstAny := 0
	for i, v := range p99 {
		if v > threshold {
			firstAny = i + 1
			break
		}
	}
	strict := countFirstTrigger(p99)
	fmt.Printf("宽松规则首次触发=day%d  严格规则首次触发=day%d\n", firstAny, strict)
	fmt.Printf("第 %d 天观测: %v (ms)\n", len(p99), p99)
	if strict > 0 {
		s := strict - 1
		fmt.Printf("严格判定窗: day%d=%v day%d=%v day%d=%v\n",
			s-1, p99[s-2], s, p99[s-1], s+1, p99[s])
	}
}
