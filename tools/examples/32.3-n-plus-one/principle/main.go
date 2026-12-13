// 32.3 原理版：不装任何数据库，用纯 Go 的 slice + map 看清 N+1 与批量取的形状差别。
// 只演示「查多少次」，耗时随机器漂移，看结构不看末位。
package main

import (
	"fmt"
	"time"
)

type order struct {
	ID      string
	BuyerID int
}

type buyer struct {
	ID   int
	Name string
}

func main() {
	const (
		orderCount = 5000
		buyerCount = 500
	)

	// 造数据：5000 张订单，买家 ID 在 0..499 之间循环。
	orders := make([]order, orderCount)
	for i := range orders {
		orders[i] = order{ID: fmt.Sprintf("o%d", i), BuyerID: i % buyerCount}
	}
	buyers := make([]buyer, buyerCount)
	for i := range buyers {
		buyers[i] = buyer{ID: i, Name: fmt.Sprintf("buyer-%d", i)}
	}
	buyerByID := make(map[int]buyer, buyerCount)
	for _, b := range buyers {
		buyerByID[b.ID] = b
	}

	fmt.Printf("数据：%d 张订单，%d 个买家\n", len(orders), len(buyers))

	// 做法 A：N+1 —— 每张订单「查一次买家」，共 orderCount 次查找。
	n1Calls := 0
	t0 := time.Now()
	for _, o := range orders {
		b, ok := buyerByID[o.BuyerID] // 把这次 map 查找当成一次 repo.GetUser
		if ok {
			_ = b.Name
		}
		n1Calls++
	}
	n1Elapsed := time.Since(t0)

	// 做法 B：批量取 —— 先一次把买家取回，建好索引，再逐单从本地索引取。
	batchCalls := 0
	t1 := time.Now()
	local := make(map[int]buyer, len(buyers))
	for _, b := range buyers {
		local[b.ID] = b
	}
	batchCalls++ // 这一次是「批量取回」
	for _, o := range orders {
		b, ok := local[o.BuyerID]
		if ok {
			_ = b.Name
		}
	}
	batchElapsed := time.Since(t1)

	fmt.Printf("N+1：查 %d 次，耗时 %v\n", n1Calls, n1Elapsed)
	fmt.Printf("批量取：查 %d 次，耗时 %v\n", batchCalls, batchElapsed)
	fmt.Printf("内存里两者都是 map 查找，耗时同量级——这正是 N+1 被掩盖的原因\n")
}
