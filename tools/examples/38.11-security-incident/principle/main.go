package main

import (
	"fmt"
	"time"
)

type phase struct {
	name      string
	from, to time.Time
}

func (p phase) hours() float64 { return p.to.Sub(p.from).Hours() }

func parse(s string) time.Time {
	t, err := time.Parse("2006-01-02 15:04", s)
	if err != nil {
		panic(err)
	}
	return t
}

func main() {
	t0 := parse("2026-03-02 14:00") // 初始入侵（事后从日志倒推）
	t1 := parse("2026-03-03 09:00") // 告警触发
	t2 := parse("2026-03-03 09:40") // 有人认领
	t3 := parse("2026-03-04 02:00") // 遏制完成
	t4 := parse("2026-03-04 18:00") // 根除完成
	t5 := parse("2026-03-05 10:00") // 业务恢复

	phases := []phase{
		{"检测（入侵→告警）", t0, t1},
		{"响应（告警→认领）", t1, t2},
		{"遏制（认领→隔离）", t2, t3},
		{"根除（隔离→清除）", t3, t4},
		{"恢复（清除→恢复）", t4, t5},
	}
	fmt.Println("【一】五段耗时（外传速率 2000 条/小时，示例值）")
	var total float64
	for _, p := range phases {
		total += p.hours()
		fmt.Printf("%-26s %5.1fh\n", p.name, p.hours())
	}
	fmt.Printf("%-26s %5.1fh\n", "合计（入侵→恢复）", total)

	dwell := t3.Sub(t0).Hours()
	detect := t1.Sub(t0).Hours()
	const rate = 2000.0
	fmt.Println("\n【二】暴露量 = 速率 × 窗口（窗口止于遏制完成）")
	fmt.Printf("暴露窗口 %.1fh × %.0f 条/h = %.0f 条记录\n", dwell, rate, dwell*rate)
	faster := dwell - detect + 1
	fmt.Printf("若检测从 %.1fh 压到 1h，暴露量 = %.0f 条（降 %.0f%%）\n",
		detect, faster*rate, 100*(1-faster/dwell))

	deadline := t1.Add(72 * time.Hour)
	fmt.Println("\n【三】通报时限（从知道起算）")
	fmt.Printf("72 小时口径截止：%s；实际遏制：%s\n",
		deadline.Format("2006-01-02 15:04"), t3.Format("2006-01-02 15:04"))
	fmt.Println("\n【四】关键指标")
	fmt.Printf("MTTD %.1fh · MTTA %.1fh · MTTC %.1fh · MTTR %.1fh\n",
		t1.Sub(t0).Hours(), t2.Sub(t1).Hours(), t3.Sub(t2).Hours(), t5.Sub(t1).Hours())
}
