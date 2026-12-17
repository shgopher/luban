package main

import "fmt"

// 升级策略：一个时间盒 + 一列按顺序叫的人。
type policy struct {
	ackTimeout int // 分钟：等多久没人 ack 就升级到下一层
	tiers      []string
}

type incident struct {
	id     string
	sev    string
	start  string
	acker  string // 最终接手的人；空 = 没人接
	ackMin int    // 第几分钟接手；-1 = 没人接
}

type page struct {
	min  int
	who  string
	note string
}

// simulate 返回这起事故按时间盒会依次叫到哪些人。
func simulate(p policy, in incident) []page {
	var pages []page
	for i, who := range p.tiers {
		at := p.ackTimeout * i
		// 到这一层被叫之前，已经有人接手了：不再打扰后面的人
		if in.ackMin >= 0 && in.ackMin <= at {
			break
		}
		note := "首轮"
		if i > 0 {
			note = "上一位未 ack，升级"
		}
		pages = append(pages, page{at, who, note})
		// 在下一层被叫之前接手：停止升级
		next := p.ackTimeout * (i + 1)
		if in.ackMin >= 0 && in.ackMin < next {
			break
		}
	}
	return pages
}

func main() {
	p := policy{ackTimeout: 5, tiers: []string{"primary(order)", "secondary(platform)", "manager", "director"}}
	incidents := []incident{
		{"INC-1", "P1", "02:00", "primary(order)", 3},
		{"INC-2", "P0", "02:00", "secondary(platform)", 12},
		{"INC-3", "P0", "03:20", "", -1},
	}

	fmt.Println("原理版：升级路径是时间盒（每层 5 分钟，超时无人 ack 就叫下一层）")
	fmt.Println("输入：4 层 primary → secondary → manager → director；ackTimeout=5 分钟")
	fmt.Println()

	total := map[string]int{}
	pagesAll, escalations := 0, 0
	for _, in := range incidents {
		fmt.Printf("== %s %s 开始（%s）==\n", in.id, in.sev, in.start)
		pages := simulate(p, in)
		for _, pg := range pages {
			fmt.Printf("  +%2dmin  page %-22s %s\n", pg.min, pg.who, pg.note)
		}
		if in.ackMin >= 0 {
			fmt.Printf("  +%2dmin  %s ack，停止升级\n", in.ackMin, in.acker)
		} else {
			fmt.Println("  无人 ack：四层都叫过，仍未接 → 触发备用流程（二线负责人/事故响应）")
		}
		pagesAll += len(pages)
		if len(pages) > 1 {
			escalations += len(pages) - 1
		}
		for _, pg := range pages {
			total[pg.who]++
		}
		fmt.Println()
	}

	fmt.Println("== 值班负荷 ==")
	for _, who := range p.tiers {
		if total[who] > 0 {
			fmt.Printf("  %-22s %d 次\n", who, total[who])
		}
	}
	fmt.Printf("  本班次共 %d 次呼叫（%d 起事故，%d 次升级）\n", pagesAll, len(incidents), escalations)
	fmt.Println("  判据：夜班 >1 次/班、或 >20% 的呼叫无人立即接，就要改路由/阈值/排班")
}