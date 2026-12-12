package main

import "fmt"

const (
	dbGiB     = 1024.0 // 全量数据量
	dailyRate = 0.05   // 每天变更 5%
	mbs       = 200.0  // 备份与恢复吞吐同为 200 MB/s
	days      = 30
)

func change() float64 { return dbGiB * dailyRate }

func mins(gib float64) float64 { return gib * 1024 / mbs / 60 }

type plan struct {
	name       string
	files      int
	totalGiB   float64
	restoreN   int
	restoreGiB float64
	rpoHours   float64
}

func main() {
	full, inc := dbGiB, change()
	fulls := days/7 + 1 // 第 0、7、14、21、28 天
	diff := 0.0
	for d := 0; d < days; d++ {
		if d%7 != 0 {
			diff += inc * float64(d%7)
		}
	}
	plans := []plan{
		{"每天全量", days, float64(days) * full, 1, full, 24},
		{"周全量+日增量", days, float64(fulls)*full + float64(days-fulls)*inc, 7, full + 6*inc, 24},
		{"周全量+日差异", days, float64(fulls)*full + diff, 2, full + 6*inc, 24},
		{"周全量+6h增量", fulls + (days*4 - fulls*4), float64(fulls)*full + float64(days*4-fulls*4)*(inc/4), 25, full + 24*(inc/4), 6},
	}
	fmt.Printf("数据 %.0f GiB，日变更 %.1f GiB，吞吐 %.0f MB/s，周期 %d 天\n", full, inc, mbs, days)
	fmt.Printf("%-16s %6s %10s %8s %9s %5s\n", "策略", "文件数", "总占用TiB", "恢复文件", "恢复耗时", "RPO")
	for _, p := range plans {
		fmt.Printf("%-16s %8d %10.2f %10d %8.1fmin %4.0fh\n",
			p.name, p.files, p.totalGiB/1024, p.restoreN, mins(p.restoreGiB), p.rpoHours)
	}
	fmt.Printf("增量链：全量 %.0f + 6×%.1f = %.0f GiB → %.1f 分钟，断一环全废\n",
		full, inc, full+6*inc, mins(full+6*inc))
	fmt.Printf("差异链：全量 %.0f + 1×%.0f = %.0f GiB → %.1f 分钟，只依赖 2 个文件\n",
		full, 6*inc, full+6*inc, mins(full+6*inc))
}
