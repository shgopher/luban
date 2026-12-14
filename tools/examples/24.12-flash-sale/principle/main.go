package main

import "fmt"

type snap struct {
	used, left, sold, hist int
	done                   map[string]bool
}

// apply 按「次数 → 库存 → 支付 → 已售与历史」推进一单；done 让重放变成空动作。
func apply(s *snap, id string, limitOK, stockOK, payOK bool) string {
	if s.done[id] {
		return "replay: skipped"
	}
	if !limitOK {
		return "INIT: limit fail"
	}
	s.used += 2
	if !stockOK {
		s.used -= 2
		return "CANCELLED: times refunded"
	}
	s.left--
	if !payOK {
		s.left++
		s.used -= 2
		return "ROLLED_BACK: stock+times refunded"
	}
	s.sold++
	s.hist++
	s.done[id] = true
	return "DONE"
}

func main() {
	s := &snap{left: 2, done: map[string]bool{}}
	cases := []struct {
		id                string
		limit, stock, pay bool
	}{
		{"o-1", true, true, true},
		{"o-1", true, true, true},
		{"o-2", true, false, true},
		{"o-3", false, true, true},
		{"o-4", true, true, false},
	}
	for _, c := range cases {
		r := apply(s, c.id, c.limit, c.stock, c.pay)
		fmt.Printf("%-4s %-34s used=%d left=%d sold=%d hist=%d\n", c.id, r, s.used, s.left, s.sold, s.hist)
	}
}
