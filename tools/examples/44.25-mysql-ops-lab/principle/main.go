package main

import "fmt"

// 一行订单；字段顺序与 lab4425.orders 的表定义一致。
type Row struct {
	ID     int
	UserID int
	Amount int
	Note   string
}

// Event 是一条 binlog 行事件：Write_rows 只带 New，Delete_rows 只带 Old，
// Update_rows 两个镜像都带。真实 binlog 由 mysqlbinlog -vv 解码得到。
type Event struct {
	Kind    string
	Old, New Row
}

func (r Row) values() string {
	return fmt.Sprintf("(%d,%d,%d,'%s')", r.ID, r.UserID, r.Amount, r.Note)
}

// invert 把一条事件反写成补偿 SQL，这就是「闪回」的全部代数。
func invert(e Event) string {
	switch e.Kind {
	case "Write_rows":
		return fmt.Sprintf("DELETE FROM orders WHERE id=%d;", e.New.ID)
	case "Delete_rows":
		return "INSERT INTO orders(id,user_id,amount,note) VALUES " + e.Old.values() + ";"
	case "Update_rows":
		return fmt.Sprintf("UPDATE orders SET user_id=%d,amount=%d,note='%s' WHERE id=%d;",
			e.Old.UserID, e.Old.Amount, e.Old.Note, e.Old.ID)
	}
	return "-- unknown event"
}

func main() {
	events := []Event{
		{Kind: "Write_rows", New: Row{ID: 1, UserID: 101, Amount: 199, Note: "alice"}},
		{Kind: "Delete_rows", Old: Row{ID: 2, UserID: 102, Amount: 299, Note: "bob"}},
		{Kind: "Update_rows", Old: Row{ID: 3, UserID: 103, Amount: 399, Note: "carol"},
			New: Row{ID: 3, UserID: 103, Amount: 499, Note: "carol2"}},
	}
	for i, e := range events {
		fmt.Printf("event %d  %-12s -> %s\n", i+1, e.Kind, invert(e))
	}
}
