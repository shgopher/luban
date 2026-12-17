// Package counterfixed 是 counter 的修复版：用 atomic.Int64 把"读-改-写"合成一次原子操作。
package counterfixed

import "sync/atomic"

// Counter 用原子整数替代裸 int。
type Counter struct {
	n atomic.Int64
}

// Inc 原子地加一；原子操作在 CPU 层面不可分割，多个 goroutine 同时调用也不会丢更新。
func (c *Counter) Inc() { c.n.Add(1) }

// N 原子地读当前值。
func (c *Counter) N() int64 { return c.n.Load() }
