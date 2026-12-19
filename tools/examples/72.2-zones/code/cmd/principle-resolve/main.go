// 原理版：一条墙钟读数在一个时区里到底对应几个真实瞬间。
package main

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// resolve 把「年月日时分」这组钟面读数放回 loc，返回它真实对应的全部瞬时。
// 平常 1 个；春季拨快那段钟面不存在（gap）→ 0 个；秋季拨回那段出现两次（overlap）→ 2 个。
func resolve(loc *time.Location, wall time.Time) []time.Time {
	seen := map[int64]time.Time{}
	// 真实偏移都在 −12:00～+14:00 之间、且是 15 分钟的整数倍：逐个试，
	// 把墙钟减去偏移得到瞬时，再读回 loc，只有读回来还是同一个钟面才算数。
	for k := -48; k <= 56; k++ {
		cand := wall.Add(-time.Duration(k) * 15 * time.Minute)
		lt := cand.In(loc)
		if lt.Year() == wall.Year() && lt.Month() == wall.Month() && lt.Day() == wall.Day() &&
			lt.Hour() == wall.Hour() && lt.Minute() == wall.Minute() {
			seen[cand.Unix()] = cand.UTC()
		}
	}
	out := make([]time.Time, 0, len(seen))
	for _, t := range seen {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Before(out[j]) })
	return out
}

func main() {
	cases := [][2]string{
		{"America/New_York", "2026-03-08 02:30"},    // 春季拨快，钟面不存在
		{"America/New_York", "2026-11-01 01:30"},    // 秋季拨回，钟面出现两次
		{"Australia/Lord_Howe", "2026-04-05 01:30"}, // 只拨 30 分钟
		{"Asia/Shanghai", "2026-03-08 02:30"},       // 本地不切 DST
	}
	fmt.Println("| 时区 | 墙钟 | 候选数 | 候选瞬时（UTC） |")
	fmt.Println("|---|---|---|---|")
	for _, c := range cases {
		loc, err := time.LoadLocation(c[0])
		if err != nil {
			panic(err)
		}
		wall, err := time.Parse("2006-01-02 15:04", c[1]) // 只借字段，别当瞬时用
		if err != nil {
			panic(err)
		}
		got := resolve(loc, wall)
		us := make([]string, 0, len(got))
		for _, t := range got {
			us = append(us, t.Format("15:04:05Z"))
		}
		fmt.Printf("| %s | %s | %d | [%s] |\n", c[0], c[1], len(got), strings.Join(us, " "))
	}
}