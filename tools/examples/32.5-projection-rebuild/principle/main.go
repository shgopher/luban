// 32.5 原理版：只用 Go 标准库，演示「投影 = 把事件折叠成一行」与「重建 = 从头折叠一遍」。
// 输入固定为 4 条订单事件；覆盖式 upsert 让重放任意次结果不变。
package main

import (
	"fmt"
	"sort"
)

type event struct {
	seq        int
	id, status string
	amount     int
}

type row struct {
	status string
	total  int
}

// fold 从头扫事件，按订单号覆盖式算出整行；同一输入跑几次结果相同。
func fold(log []event) map[string]row {
	view := map[string]row{}
	for _, e := range log {
		r := view[e.id]
		if e.status != "" {
			r.status = e.status
		}
		r.total = e.amount // 覆盖，不是 +=：这是幂等的根
		view[e.id] = r
	}
	return view
}

func show(label string, view map[string]row) {
	ids := []string{}
	for id := range view {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	fmt.Println(label)
	for _, id := range ids {
		fmt.Printf("  %s status=%s total=%d\n", id, view[id].status, view[id].total)
	}
}

func main() {
	log := []event{
		{1, "o1", "placed", 100}, {2, "o2", "placed", 200},
		{3, "o1", "paid", 100}, {4, "o2", "paid", 200},
	}
	show("初始投影（消费到 seq=2）：", fold(log[:2]))
	show("首次重建（从头重放 4 条）：", fold(log))
	fmt.Println("再重建一次结果相同：", fmt.Sprint(fold(log)) == fmt.Sprint(fold(log)))

	bad := map[string]row{}
	for round := 0; round < 2; round++ { // 对照：把覆盖改成累加
		for _, e := range log {
			r := bad[e.id]
			r.status = e.status
			r.total += e.amount
			bad[e.id] = r
		}
	}
	show("反例（余额 += 金额，同一批事件重放两次）：", bad)
}
