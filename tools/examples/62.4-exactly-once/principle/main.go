// 62.4 原理版：20 条事件、每 5 条一个 checkpoint，看四种崩溃/提交时机下 sink 里多出几条。
// 只依赖标准库：GO111MODULE=off go run main.go
package main

import "fmt"

const (
	total = 20 // 20 条事件，每条让计数器 +1
	batch = 5  // 每 5 条一个 checkpoint
)

// sink 模拟支持事务的写入端：staged 里的写入对外不可见，commit 后才可见。
type sink struct {
	visible int             // 对外可见的计数
	staged  int             // 当前事务已写入、尚未提交的条数
	done    map[string]bool // 已提交过的事务；重复 commit 不再累加（幂等）
}

func (s *sink) write() { s.staged++ }

func (s *sink) commit(tx string) {
	if s.done[tx] {
		return
	}
	s.visible += s.staged
	s.staged = 0
	s.done[tx] = true
}

func (s *sink) abort() { s.staged = 0 }

type checkpoint struct {
	offset int    // 输入位点：已处理到第几条
	tx     string // 检查点里记下的未决事务
}

// process 从 from 往前跑；mode 决定协议顺序和崩溃点。返回最近一次完成的 checkpoint。
func process(s *sink, cp *checkpoint, seq *int, from int, mode string) *checkpoint {
	tx := ""
	for i := from; i <= total; i++ {
		if mode == "at-least-once" { // 没有事务：写一条可见一条
			s.visible++
			if i%batch == 0 {
				cp = &checkpoint{offset: i}
			}
			if i == 7 && from == 1 { // 写完第 7 条崩溃，最近完成的 checkpoint 是 5
				return cp
			}
			continue
		}
		if (i-1)%batch == 0 { // 新的一批，开一个新事务
			*seq++
			tx = fmt.Sprintf("tx-%d", *seq)
		}
		s.write()
		if i%batch != 0 {
			continue
		}
		// 一批结束：正常顺序是 preCommit -> checkpoint 完成 -> commit。
		switch {
		case mode == "beforeCPDone" && i == 10:
			return cp // 崩溃：checkpoint 10 没完成，tx 未提交
		case mode == "commitEarly" && i == 10:
			s.commit(tx) // 错误顺序：checkpoint 还没完成就 commit
			return cp    // 崩溃：恢复点仍是 checkpoint 5
		}
		cp = &checkpoint{offset: i, tx: tx} // checkpoint 完成，快照里记下事务号
		if mode == "beforeCommit" && i == 10 {
			return cp // 崩溃：checkpoint 10 已完成，commit 还没执行
		}
		s.commit(tx)
		if mode == "afterCommit" && i == 10 {
			return cp // 崩溃：checkpoint 10 已完成，commit 也已生效
		}
	}
	return cp
}

// recover 模拟重启：先按 checkpoint 补提交（已提交则是空操作），
// 再丢掉没进 checkpoint 的 staged，最后从位点之后重放。
func recover(s *sink, cp *checkpoint, seq *int, mode string) int {
	s.commit(cp.tx)
	s.abort()
	next := "normal"
	if mode == "at-least-once" {
		next = "at-least-once"
	}
	process(s, cp, seq, cp.offset+1, next)
	return s.visible
}

func main() {
	cases := []struct {
		name, mode string
	}{
		{"at-least-once crash@7", "at-least-once"},
		{"2PC crash before CP done", "beforeCPDone"},
		{"2PC crash after CP, before commit", "beforeCommit"},
		{"2PC crash after commit", "afterCommit"},
		{"2PC commit before CP done", "commitEarly"},
	}
	fmt.Println("=== 20 条 +1 事件，每 5 条一个 checkpoint ===")
	fmt.Printf("%-36s %-6s %-7s %-4s %s\n", "scenario", "sink", "expect", "dup", "lost")
	for _, c := range cases {
		s := &sink{done: map[string]bool{}}
		seq := 0
		cp := process(s, &checkpoint{}, &seq, 1, c.mode)
		got := recover(s, cp, &seq, c.mode)
		dup, lost := got-total, total-got
		if dup < 0 {
			dup = 0
		}
		if lost < 0 {
			lost = 0
		}
		fmt.Printf("%-36s %-6d %-7d %-4d %d\n", c.name, got, total, dup, lost)
	}
	fmt.Println("恢复规则：1) 按 checkpoint 里的 tx 补提交（幂等）2) 未进 checkpoint 的 staged 丢弃 3) 从位点后重放")
}
