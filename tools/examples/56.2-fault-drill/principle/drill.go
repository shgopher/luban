package main

import "fmt"

type phase struct {
	name           string
	target, actual int // 秒
}

func main() {
	phases := []phase{{"发现", 120, 90}, {"决策", 300, 500}, {"执行", 600, 540}, {"验证", 300, 360}}
	total, pass := 0, true
	for _, p := range phases {
		status := "PASS"             // 实际 <= 目标：记录基线
		if p.actual > p.target*3/2 { // 超过 1.5 倍上限：这一段的流程有断点
			status, pass = "FAIL", false
		} else if p.actual > p.target {
			status = "WARN"
		}
		fmt.Printf("%s：目标 %ds，实际 %ds → %s\n", p.name, p.target, p.actual, status)
		total += p.actual
	}
	fmt.Printf("总耗时 %ds / RTO 1800s，通过=%v\n", total, pass && total <= 1800)
	fresh := 0
	for _, it := range []struct { // 距上次演练的天数；-1 = 从未演练
		name string
		days int
	}{{"主库故障", 12}, {"机房断电", 220}, {"缓存全挂", 95}, {"消息积压", 400}, {"证书过期", -1}} {
		switch {
		case it.days < 0:
			fmt.Printf("%s：从未演练\n", it.name)
		case it.days > 180:
			fmt.Printf("%s：上次 %d 天前 → 已过期\n", it.name, it.days)
		default:
			fresh++
			fmt.Printf("%s：上次 %d 天前 → ok\n", it.name, it.days)
		}
	}
	fmt.Printf("有效覆盖 %d/5\n", fresh)
}
