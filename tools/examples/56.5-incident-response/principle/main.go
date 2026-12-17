// 原理版：给定影响面与阶段耗时，算出事故等级、通报节奏和超时缺口。
// 只算账，不依赖任何中间件；go run main.go 即可复现。
package main

import (
	"fmt"
	"strings"
	"unicode"
)

type impact struct {
	name     string  // 场景名
	usersPct float64 // 受影响用户比例（%）
	revenue  float64 // 预计资损（万元/小时）
	burn     float64 // 错误预算燃烧倍率
	dataLoss bool    // 是否数据丢失/错乱
	security bool    // 是否安全事件
}

type plan struct {
	sev        string // 事故等级
	ic         string // 是否需要事故指挥
	commsMin   int    // 每多少分钟通报一次
	statusPage bool   // 是否挂状态页
	execNotify bool   // 是否通知高管
	postmortem bool   // 是否必须复盘
	reason     string // 命中的规则
}

// classify 按「就高不就低」的阈值先匹配最严重的一条。
func classify(i impact) plan {
	switch {
	case i.security:
		return plan{"S1", "必须", 15, true, true, true, "安全事件"}
	case i.dataLoss:
		return plan{"S1", "必须", 15, true, true, true, "数据丢失/错乱"}
	case i.usersPct >= 30 || i.revenue >= 100 || i.burn >= 14.4:
		return plan{"S1", "必须", 15, true, true, true, "影响面/资损/燃烧率触顶"}
	case i.usersPct >= 5 || i.revenue >= 20 || i.burn >= 6:
		return plan{"S2", "必须", 30, true, true, true, "部分用户受影响或快速燃烧"}
	case i.usersPct >= 1 || i.revenue > 0 || i.burn >= 1:
		return plan{"S3", "建议", 60, false, false, true, "可感知但可降级/慢烧"}
	default:
		return plan{"S4", "不需要", 120, false, false, false, "无用户感知"}
	}
}

// width 按终端显示宽度算：中文占 2 列，英文和数字占 1 列。
func width(s string) int {
	w := 0
	for _, r := range s {
		if unicode.Is(unicode.Han, r) || strings.ContainsRune("【】（）｜，", r) {
			w += 2
		} else {
			w++
		}
	}
	return w
}

func pad(s string, n int) string {
	if d := n - width(s); d > 0 {
		return s + strings.Repeat(" ", d)
	}
	return s
}

func main() {
	cases := []impact{
		{"支付成功率 99.9%→90%", 40, 200, 20, false, false},
		{"某地域错误率 5%", 8, 30, 7, false, false},
		{"推荐降级 1.5% 用户可感", 1.5, 0, 1.0, false, false},
		{"消息积压，用户无感", 0, 0, 0.8, false, false},
		{"订单表被误删", 2, 5, 3, true, false},
	}
	fmt.Println("== 分级（示例阈值）==")
	fmt.Println(pad("场景", 24), pad("级别", 5), pad("IC", 5), pad("通报间隔", 9),
		pad("状态页", 7), pad("通知高管", 9), pad("复盘", 5), "依据")
	for _, c := range cases {
		p := classify(c)
		fmt.Println(pad(c.name, 24), pad(p.sev, 5), pad(p.ic, 5),
			pad(fmt.Sprintf("%d 分钟", p.commsMin), 9),
			pad(fmt.Sprint(p.statusPage), 7), pad(fmt.Sprint(p.execNotify), 9),
			pad(fmt.Sprint(p.postmortem), 5), p.reason)
	}

	// S1 时间线：10:02 发现，每段实际耗时与目标比，算出超时与通报次数。
	phases := []struct {
		name        string
		target, act int
	}{
		{"发现→认领", 5, 6},
		{"认领→宣布", 5, 9},
		{"宣布→止血", 30, 38},
		{"止血→确认恢复", 30, 95},
	}
	fmt.Println("\n== S1 时间线（支付故障，10:02 发现）==")
	clock, total, breach, stop := 2, 0, 0, 0 // clock 是从 10:00 起算的分钟数
	for _, ph := range phases {
		over := ph.act - ph.target
		status := "ok"
		if over > 0 {
			status = fmt.Sprintf("超 %d 分钟", over)
			breach++
		}
		clock += ph.act
		total += ph.act
		if ph.name == "宣布→止血" {
			stop = total // 止血发生在 10:55，失败从这一刻起不再累积
		}
		fmt.Printf("  %s 目标 %2d 实际 %2d  %s  （%02d:%02d）\n",
			pad(ph.name, 16), ph.target, ph.act, pad(status, 10), 10+clock/60, clock%60)
	}
	updates := (total - 15) / 15 // 宣布在 10:17，之后每 15 分钟一条，直到 12:30
	fmt.Printf("  从发现到确认恢复：%d 分钟，%d 个阶段超时，按 15 分钟节奏更新 %d 次\n",
		total, breach, updates)
	fmt.Printf("  影响：800 笔/分钟 × %d 分钟 = %d 笔失败（止血后不再累积）\n", stop, 800*stop)
}