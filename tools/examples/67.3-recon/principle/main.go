// 原理版：4 笔平台账 vs 5 笔渠道账单，逐笔分成五类判定。
package main

import (
	"fmt"
	"sort"
	"time"
)

type rec struct {
	status, paidAt string
	amt            int64 // 单位：分，不用 float64
}

func main() {
	ledger := map[string]rec{"T1": {"SUCCESS", "", 1000}, "T2": {"SUCCESS", "", 2000}, "T3": {"REFUNDED", "", 500}, "T4": {"SUCCESS", "", 300}}
	channel := map[string]rec{
		"T1": {"SUCCESS", "2026-12-17 14:00:00", 1000}, "T2": {"SUCCESS", "2026-12-17 15:05:00", 1800},
		"T3": {"SUCCESS", "2026-12-17 15:00:00", 500}, "T5": {"SUCCESS", "2026-12-17 16:00:00", 800},
		"T6": {"SUCCESS", "2026-12-17 23:59:55", 400},
	}
	ids := []string{}
	for id := range ledger {
		ids = append(ids, id)
	}
	for id := range channel {
		if _, ok := ledger[id]; !ok {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids) // map 遍历顺序随机，排序后输出才可复现

	okN, longN, shortN, amtN, statusN, timeN := 0, 0, 0, 0, 0, 0
	for _, id := range ids {
		l, inL := ledger[id]
		c, inC := channel[id]
		switch {
		case inL && inC && l.amt != c.amt:
			amtN++
			fmt.Printf("%s 金额不一致：平台=%d 渠道=%d（分）\n", id, l.amt, c.amt)
		case inL && inC && l.status != c.status:
			statusN++
			fmt.Printf("%s 状态不一致：平台=%s 渠道=%s\n", id, l.status, c.status)
		case inL && inC:
			okN++
			fmt.Printf("%s 平：%s %d 分\n", id, l.status, l.amt)
		case inL: // 平台有、渠道无
			shortN++
			fmt.Printf("%s 短款：平台有、渠道无\n", id)
		default: // 渠道有、平台无：看支付时刻离日切多远
			paid, _ := time.Parse("2006-01-02 15:04:05", c.paidAt)
			cut := time.Date(paid.Year(), paid.Month(), paid.Day(), 0, 0, 0, 0, paid.Location()).AddDate(0, 0, 1)
			if cut.Sub(paid) <= 5*time.Minute {
				timeN++
				fmt.Printf("%s 时间差：渠道 %s 支付，距日切 %s，下一窗口复核\n", id, paid.Format("15:04:05"), cut.Sub(paid))
				continue
			}
			longN++
			fmt.Printf("%s 长款：渠道有、平台无\n", id)
		}
	}
	fmt.Printf("合计：平=%d 长款=%d 短款=%d 金额不一致=%d 状态不一致=%d 时间差=%d\n", okN, longN, shortN, amtN, statusN, timeN)
}
