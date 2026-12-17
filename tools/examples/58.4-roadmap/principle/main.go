package main

import (
	"fmt"
	"sort"
)

type item struct {
	name          string
	deps          []string
	effort, value int
}

func main() {
	items := []item{
		{"统一入口网关", nil, 4, 3}, {"抽取订单域", nil, 6, 5},
		{"可观测性统一", nil, 3, 2}, {"灰度发布平台", []string{"统一入口网关"}, 4, 3},
		{"订单库拆分", []string{"抽取订单域"}, 5, 5},
		{"消息队列迁移", []string{"抽取订单域", "统一入口网关"}, 4, 4},
		{"旧单体下线", []string{"订单库拆分", "消息队列迁移"}, 3, 5},
	}
	capacity, done := 10, map[string]bool{}
	for wave := 1; len(items) > 0; wave++ {
		var ready, next []item
		for _, it := range items {
			ok := true
			for _, d := range it.deps {
				ok = ok && done[d]
			}
			if ok {
				ready = append(ready, it)
			} else {
				next = append(next, it)
			}
		}
		if len(ready) == 0 {
			fmt.Println("依赖成环或引用了不存在的项，排期中止")
			return
		}
		sort.Slice(ready, func(i, j int) bool { return ready[i].value > ready[j].value })
		used := 0
		for _, it := range ready {
			if used+it.effort > capacity && used > 0 {
				next = append(next, it)
				continue
			}
			used, done[it.name] = used+it.effort, true
			fmt.Printf("Wave %d  %s（%d 人周，价值 %d）\n", wave, it.name, it.effort, it.value)
		}
		fmt.Printf("        容量 %d/%d\n", used, capacity)
		items = next
	}
}
