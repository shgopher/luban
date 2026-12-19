// 实时特征：事件时间口径下，近 5 分钟（300 秒）的交易笔数与金额。
// 窗口是闭区间 [now-window, now]：既不能收未来事件（ts > now），也不能把边界算错。
package main

import "fmt"

type event struct {
	ts, amount int // 事件时间（秒）、金额（元）
}

// window 统计窗口内笔数与金额；leftClosed=false 表示左边界改成开区间 (now-win, now]。
func window(events []event, now, win int, leftClosed bool) (count, sum int) {
	for _, e := range events {
		if e.ts > now {
			continue // 未来事件：还没发生，绝不能进窗口
		}
		age := now - e.ts
		if age < win || (leftClosed && age == win) {
			count++
			sum += e.amount
		}
	}
	return count, sum
}

func main() {
	now, win := 300, 300
	events := []event{{0, 100}, {60, 200}, {120, 300}, {240, 400}, {300, 500},
		{600, 900}} // 最后一条是未来事件：演示少写 ts<=now 的后果

	cnt, sum := window(events, now, win, true)
	verdict := "不触发"
	if cnt > 5 || sum > 1000 {
		verdict = "触发频次规则"
	}
	fmt.Printf("事件时间窗口 [%d,%d]：笔数=%d 金额=%d\n", now-win, now, cnt, sum)
	fmt.Printf("判据：窗口内笔数 > 5 或金额 > 1000 → %s\n", verdict)

	// 对照 1：漏掉 e.ts <= now，600 秒的未来事件被算进来——特征穿越。
	badCnt, badSum := 0, 0
	for _, e := range events {
		if now-e.ts <= win {
			badCnt++
			badSum += e.amount
		}
	}
	fmt.Printf("少了 ts<=now：笔数=%d 金额=%d（把 600 秒的未来事件也算进来了）\n", badCnt, badSum)

	// 对照 2：左边界改成开区间，0 秒那笔落在边界上被丢掉。
	openCnt, openSum := window(events, now, win, false)
	fmt.Printf("左边界改为 <：笔数=%d 金额=%d（0 秒那笔落在边界上被丢掉）\n", openCnt, openSum)
}
