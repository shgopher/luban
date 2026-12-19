// 72.2 多时区处理 · 节假日日历/周起始/财年增补 · 原理版：纯 Go 标准库。
package main

import (
	"fmt"
	"time"
)

// 节假日日历：按地区存日期（真实上线要每年同步，农历节日要查表或库）。
var holidays = map[string]map[string]bool{
	"DE": {"2026-12-25": true, "2026-12-26": true, "2027-01-01": true},
	"US": {"2026-12-25": true, "2027-01-01": true},
	"JP": {"2026-11-23": true, "2027-01-01": true},
}

// 周起始：0=周日，1=周一，6=周六。
var weekStart = map[string]time.Weekday{"US": time.Sunday, "DE": time.Monday, "CN": time.Monday, "JP": time.Sunday}

// 财年起始月日。
type fiscal struct {
	month  time.Month
	day    int
	label  string
	offset int // 财年按结束时年份称呼时为 1（美国 FY2027 = 2026-10-01 起）
}

var fiscals = map[string]fiscal{
	"US": {time.October, 1, "FY%d", 1}, // 美国联邦财年 10-01 起，以结束年份命名
	"JP": {time.April, 1, "FY%d", 0},   // 日本 4-01 起，以开始年份命名
	"DE": {time.January, 1, "CY%d", 0}, // 德国自然年
}

func isBusinessDay(region string, d time.Time) bool {
	wd := d.Weekday()
	if wd == time.Saturday || wd == time.Sunday {
		return false
	}
	return !holidays[region][d.Format("2006-01-02")]
}

// addBusinessDays 走 n 个工作日：跳过周末与该地区节假日。
func addBusinessDays(region string, from time.Time, n int) time.Time {
	d := from
	for i := 0; i < n; {
		d = d.AddDate(0, 0, 1)
		if isBusinessDay(region, d) {
			i++
		}
	}
	return d
}

func weekStartOf(region string, d time.Time) time.Time {
	ws := int(weekStart[region])
	diff := (int(d.Weekday()) - ws + 7) % 7
	return d.AddDate(0, 0, -diff)
}

func fiscalYearOf(region string, d time.Time) string {
	f := fiscals[region]
	start := time.Date(d.Year(), f.month, f.day, 0, 0, 0, 0, time.UTC)
	if d.Before(start) {
		start = start.AddDate(-1, 0, 0)
	}
	return fmt.Sprintf(f.label, start.Year()+f.offset)
}

// addMonthsClamped：1 月 31 日 + 1 个月 = 2 月 28/29 日，而不是 Go AddDate 的 3 月 3 日。
func addMonthsClamped(d time.Time, months int) time.Time {
	y, m, _ := d.Date()
	first := time.Date(y, m, 1, 0, 0, 0, 0, time.UTC).AddDate(0, months+1, -1) // 目标月最后一天
	day := d.Day()
	if last := first.Day(); day > last {
		day = last
	}
	return time.Date(first.Year(), first.Month(), day, 0, 0, 0, 0, time.UTC)
}

func main() {
	de23 := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	fmt.Println("== 1. 节假日日历：DE 2026-12-23 起 +3 个工作日 ==")
	fmt.Printf("  跳过 12-25（圣诞）、12-26（节礼日）与周末 → %s\n", addBusinessDays("DE", de23, 3).Format("2006-01-02 Mon"))
	fmt.Printf("  对照：不加节假日只跳周末 → %s\n", addBusinessDays("__noholiday__", de23, 3).Format("2006-01-02 Mon"))

	fmt.Println("== 2. 周起始：2026-12-19（周六）属于哪一周 ==")
	d := time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)
	fmt.Printf("  US（周日起）→ %s；DE（周一起）→ %s\n",
		weekStartOf("US", d).Format("2006-01-02"), weekStartOf("DE", d).Format("2006-01-02"))

	fmt.Println("== 3. 财年：2026-12-19 落在哪个财年 ==")
	for _, r := range []string{"US", "JP", "DE"} {
		fmt.Printf("  %s → %s\n", r, fiscalYearOf(r, d))
	}

	fmt.Println("== 4. 月末对齐：1 月 31 日 +1 个月 ==")
	jan31 := time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)
	fmt.Printf("  clamp → %s；Go AddDate 原生 → %s（溢出到 3 月）\n",
		addMonthsClamped(jan31, 1).Format("2006-01-02"), jan31.AddDate(0, 1, 0).Format("2006-01-02"))
	fmt.Printf("  闰年 2024-01-31 +1 月 → %s\n", addMonthsClamped(time.Date(2024, 1, 31, 0, 0, 0, 0, time.UTC), 1).Format("2006-01-02"))
}
