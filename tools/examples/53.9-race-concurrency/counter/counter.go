// Package counter 是本章的"有竞态"最小样本：两个 goroutine 同时给同一个字段加一。
package counter

// Counter 只包一个 int 字段，刻意不加锁，用来观察 -race 如何报告读写冲突。
type Counter struct {
	n int
}

// Inc 对 n 做一次自增。
// n++ 在机器层面是"读旧值 → 加一 → 写回"三步，不是原子操作。
func (c *Counter) Inc() { c.n++ }

// N 返回当前计数，只读方法，同样会和 Inc 的写形成竞态。
func (c *Counter) N() int { return c.n }
