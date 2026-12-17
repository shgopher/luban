package main

import (
	"fmt"
	"strings"
)

type postmortem struct {
	timeline []string
	actions  []string // 每条格式：动作|owner|due|verify|kind
	text     string
}

func hit(s, words string) bool {
	for _, w := range strings.Split(words, ",") {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

func score(p postmortem) int {
	good, cover, timed := 0, 0, 0
	for _, raw := range p.actions {
		a := strings.Split(raw, "|")
		if len(a) == 5 && a[1] != "" && a[2] != "" && a[3] != "" && !hit(a[0], "加强,注意,提高意识,重视,小心") {
			good++
		}
	}
	if good > 5 {
		good = 5
	}
	joined := strings.Join(p.actions, ",")
	for _, k := range []string{"prevent", "detect", "mitigate"} {
		if strings.Contains(joined, "|"+k) {
			cover += 7
		}
	}
	if cover > 20 {
		cover = 20
	}
	for _, t := range p.timeline {
		if strings.ContainsAny(t, "0123456789") && timed < 3 {
			timed++
		}
	}
	total := good*10 + cover + timed*5
	if !hit(p.text, "粗心,责任心,不小心,人为失误,某某") {
		total += 15
	}
	return total
}

func main() {
	good := postmortem{
		timeline: []string{"02:03 告警", "02:09 宣布 S1", "02:41 止血", "03:20 恢复"},
		actions: []string{
			"回调加幂等键|order|2026-12-31|重复回调测试|prevent",
			"支付成功率告警|order|2026-12-24|注入 5% 失败|detect",
			"重试改指数退避|order|2027-01-07|压测对比|mitigate",
			"对账缩到 5 分钟|finance|2027-01-16|差异 5 分钟可见|detect",
			"发布清单加幂等检查|platform|2026-12-27|按新清单发布|process",
		},
		text: "重试放大流量，且回调缺少幂等键。",
	}
	bad := postmortem{
		timeline: []string{"晚上发现缓存挂了", "重启后恢复"},
		actions: []string{
			"加强值班培训|||process",
			"给缓存命中率加告警|cache|2026-11-15|演练触发一次|detect",
			"注意检查配置|||process",
		},
		text: "这次事故是某某粗心，把超时时间写成了 0，责任心需要加强。",
	}
	for _, p := range []postmortem{good, bad} {
		fmt.Printf("得分：%d/100\n", score(p))
	}
}