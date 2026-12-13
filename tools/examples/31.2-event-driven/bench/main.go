// 2 万条事件的回查次数与 CPU 侧耗时对账：切片二分 vs 直接读字段。
package main

import (
	"fmt"
	"sort"
	"time"
)

const n = 20000

type Order struct {
	ID     string
	Amount int
}

func main() {
	orders := make([]Order, n)
	for i := range orders {
		orders[i] = Order{ID: fmt.Sprintf("o-%05d", i), Amount: i + 1}
	}
	sort.Slice(orders, func(i, j int) bool { return orders[i].ID < orders[j].ID })
	for round := 1; round <= 5; round++ {
		start := time.Now()
		sumNotify, lookups := 0, 0
		for i := 0; i < n; i++ {
			id := fmt.Sprintf("o-%05d", i)
			pos := sort.Search(len(orders), func(j int) bool { return orders[j].ID >= id })
			lookups++
			sumNotify += orders[pos].Amount
		}
		notify := time.Since(start)
		start = time.Now()
		sumCarried := 0
		for i := 0; i < n; i++ {
			sumCarried += i + 1
		}
		carried := time.Since(start)
		fmt.Printf("第 %d 次：回查 %d 次 %.3f ms / 直接读字段 0 次 %.3f ms；校验和 %d=%d\n",
			round, lookups, float64(notify.Microseconds())/1000, float64(carried.Microseconds())/1000, sumNotify, sumCarried)
	}
}
