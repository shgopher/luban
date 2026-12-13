package main

import (
	"fmt"
	"math/rand"
	"sort"
	"time"
)

type order struct {
	id     int
	day    int
	amount int
	paid   bool
}

type dayTotal struct {
	day    int
	amount int
	cnt    int
}

// buildView 模拟 REFRESH：扫一遍订单，按天累加，结果排成一张只有几行的表。
func buildView(rows []order) []dayTotal {
	view := make([]dayTotal, 0, 7)
	for _, r := range rows {
		if !r.paid {
			continue
		}
		found := -1
		for i := range view {
			if view[i].day == r.day {
				found = i
				break
			}
		}
		if found < 0 {
			view = append(view, dayTotal{day: r.day})
			found = len(view) - 1
		}
		view[found].amount += r.amount
		view[found].cnt++
	}
	sort.Slice(view, func(i, j int) bool { return view[i].day < view[j].day })
	return view
}

// queryView 模拟查物化视图：在预计算好的小表里二分定位那一天。
func queryView(view []dayTotal, day int) dayTotal {
	i := sort.Search(len(view), func(i int) bool { return view[i].day >= day })
	if i < len(view) && view[i].day == day {
		return view[i]
	}
	return dayTotal{}
}

// scanDay 模拟不做物化：每次查询都从头扫原始订单。
func scanDay(rows []order, day int) dayTotal {
	var cell dayTotal
	for _, r := range rows {
		if r.paid && r.day == day {
			cell.amount += r.amount
			cell.cnt++
		}
	}
	return cell
}

func main() {
	small := []order{{1, 1, 10, true}, {2, 1, 20, true}, {3, 1, 5, false}, {4, 2, 7, true}, {5, 2, 3, true}}
	view := buildView(small)
	fmt.Printf("小样本：视图=%v，直接扫 day1=%v，直接扫 day2=%v\n", view, scanDay(small, 1), scanDay(small, 2))

	small = append(small, order{6, 1, 100, true}) // 写完订单但还没刷新视图
	fmt.Printf("新增订单后：视图 day1=%v，直接扫 day1=%v（这就是陈旧窗口）\n", queryView(view, 1), scanDay(small, 1))

	rng := rand.New(rand.NewSource(7))
	rows := make([]order, 200000)
	for i := range rows {
		rows[i] = order{id: i + 1, day: i % 7, amount: rng.Intn(100) + 1, paid: true}
	}

	t0 := time.Now()
	bigView := buildView(rows)
	build := time.Since(t0)

	const queries = 1000
	t1, sumView := time.Now(), 0
	for i := 0; i < queries; i++ {
		sumView += queryView(bigView, i%7).amount
	}
	viewTime := time.Since(t1)

	t2, sumScan := time.Now(), 0
	for i := 0; i < queries; i++ {
		sumScan += scanDay(rows, i%7).amount
	}
	scanTime := time.Since(t2)

	fmt.Printf("构建 %d 条视图一次：%v\n", len(rows), build)
	fmt.Printf("查询 %d 次：查视图 %v（校验和 %d），扫原始订单 %v（校验和 %d）\n", queries, viewTime, sumView, scanTime, sumScan)
}
