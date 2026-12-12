package main

import "fmt"

// 原理版：不连任何组件，只把「查当前表」与「读变更日志」的差别摆出来。
// 读者只要会 Go 的 struct / slice / for 就能走完；数字与正文手算一一对应。
type row struct {
	id     int
	status string
}

func main() {
	// 轮询拿到的永远是「这一刻的表」：中间态被覆盖，不在快照里。
	fmt.Println("== A. 每 5 秒查一次当前表 ==")
	polls := []struct {
		t int
		r row
	}{
		{5, row{1001, "created"}},
		{10, row{1001, "paid"}},
		{15, row{1001, "cancelled"}},
	}
	seen := map[int]string{}
	for _, p := range polls {
		seen[p.r.id] = p.r.status
		fmt.Printf("  t=%2ds 1001=%-9s 表里只留最终态\n", p.t, p.r.status)
	}
	fmt.Printf("  三次查询只看到 1 行最终状态：%v\n\n", seen)

	// 日志按位次一条一条记，写入时不覆盖：三次变更留下三条。
	fmt.Println("== B. 读变更日志（按位次）==")
	log := []struct {
		pos int
		op  string
		r   row
	}{
		{1, "c", row{1001, "created"}},
		{2, "u", row{1001, "paid"}},
		{3, "u", row{1001, "cancelled"}},
	}
	for _, e := range log {
		fmt.Printf("  pos=%d op=%s id=%d status=%s\n", e.pos, e.op, e.r.id, e.r.status)
	}
	fmt.Printf("  三条变更一条不少，paid 这个中间态也在\n\n")

	// 快照 + 续读：快照对齐到 pos=3，只从 4 开始读才不会把状态改回去。
	fmt.Println("== C. 快照之后从哪个位次续读 ==")
	fmt.Println("  快照拿到 1001=cancelled，对齐位次 pos=3")
	fmt.Println("  从 pos=4 续读：只有新写入的 1002=created —— 1 条")
	fmt.Println("  从 pos=1 重放：1001 会依次变成 created/paid/cancelled —— 旧状态倒灌")
}
