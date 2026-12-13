// 31.2 原理版：同一批事件，通知型回查 vs 携带状态型直接读字段。
// 只用 Go 标准库；seen 是幂等标记的小例子，不是消息队列。
package main

import (
	"fmt"
	"os"
)

type Event struct {
	ID, Type, OrderID, Status string
	Amount                    int
}

type Order struct {
	ID, Status string
	Amount     int
}

var orders = []Order{{"o-1", "PAID", 88}, {"o-2", "PAID", 25}}

// 4 条流条目：e-1001 重投一次，e-1003 是金额损坏的毒事件。
var events = []Event{
	{"e-1001", "OrderPaid", "o-1", "PAID", 88},
	{"e-1002", "OrderPaid", "o-2", "PAID", 25},
	{"e-1001", "OrderPaid", "o-1", "PAID", 88},
	{"e-1003", "OrderPaid", "o-9", "PAID", 0},
}

func lookup(id string) (Order, bool) {
	for _, o := range orders {
		if o.ID == id {
			return o, true
		}
	}
	return Order{}, false
}

func main() {
	mode := "carried"
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}
	seen := []string{}
	side, dlq, dup, lookups := 0, 0, 0, 0
	for i, e := range events {
		no := fmt.Sprintf("%d-0", i+1)
		if contains(seen, e.ID) {
			dup++
			fmt.Printf("流条目 %s：事件 %s 重投，幂等跳过\n", no, e.ID)
			continue
		}
		seen = append(seen, e.ID)
		amount := e.Amount
		if mode == "notify" {
			o, ok := lookup(e.OrderID)
			if !ok {
				dlq++
				fmt.Printf("流条目 %s：回查 %s 失败，进死信\n", no, e.OrderID)
				continue
			}
			lookups++
			amount = o.Amount
			fmt.Printf("流条目 %s：回查 %s 得到金额 %d\n", no, e.OrderID, amount)
		} else {
			fmt.Printf("流条目 %s：事件自带金额 %d，零回查\n", no, amount)
		}
		if amount <= 0 {
			dlq++
			fmt.Printf("流条目 %s：金额 %d 非法，进死信\n", no, amount)
			continue
		}
		side++
		fmt.Printf("流条目 %s：副作用 +1 → %d\n", no, side)
	}
	fmt.Printf("统计：流条目 %d / 唯一事件 %d / 回查 %d 次 / 副作用 %d 次 / 死信 %d / 重投跳过 %d\n",
		len(events), len(seen), lookups, side, dlq, dup)
}

func contains(xs []string, want string) bool {
	for _, x := range xs {
		if x == want {
			return true
		}
	}
	return false
}
