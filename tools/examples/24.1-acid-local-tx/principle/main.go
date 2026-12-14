// 原理版：用内存里的日志演示本地事务的原子性(A)和持久性(D)靠 undo/redo 做到。
// 不连真数据库——真数据库版在 production/。这里只回答「提交记了什么、崩溃后怎么恢复」。
package main

import "fmt"

// logRec 是一条日志：事务 tx 把行 row 从 old 改成 new。
type logRec struct {
	tx, row     string
	old, new    int
}

// recover 模拟掉电重启：内存表格清空，只靠日志把已提交的重放、未提交的撤销。
// committed 是崩溃前已落盘的提交事务集合（WAL 里的 commit 标记）。
func recover(logs []logRec, committed map[string]bool, balance []int) {
	for _, r := range logs { // 第一遍 redo：已提交的事务，写入新值
		if committed[r.tx] {
			if r.row == "A" { balance[0] = r.new } else { balance[1] = r.new }
		}
	}
	for i := len(logs) - 1; i >= 0; i-- { // 第二遍 undo：未提交的事务，倒序恢复旧值
		r := logs[i]
		if !committed[r.tx] {
			if r.row == "A" { balance[0] = r.old } else { balance[1] = r.old }
		}
	}
}

func main() {
	logs := []logRec{}           // WAL：先写日志，后改内存
	committed := map[string]bool{} // 提交标记：只有 COMMIT 成功才加入
	balance := []int{1000, 1000}  // A、B 两个账户

	// T1：转账 100，提交成功。每行改前先记日志，COMMIT 后标记已提交。
	logs = append(logs, logRec{"T1", "A", 1000, 900}, logRec{"T1", "B", 1000, 1100})
	committed["T1"] = true
	balance[0], balance[1] = 900, 1100

	// T2：转账 50，日志写了一半就崩溃，没有提交标记。
	logs = append(logs, logRec{"T2", "A", 900, 850})
	balance[0] = 850

	fmt.Printf("崩溃前内存余额：A=%d B=%d\n", balance[0], balance[1])
	balance = []int{0, 0} // 掉电：内存表格清空，只剩日志与提交标记
	recover(logs, committed, balance)
	fmt.Printf("恢复后余额：A=%d B=%d（T1 提交生效，T2 未提交被撤销）\n", balance[0], balance[1])
}
